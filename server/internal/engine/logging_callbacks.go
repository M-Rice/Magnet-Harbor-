package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"unicode/utf8"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	pp "github.com/anacrolix/torrent/peer_protocol"
)

func (l *engineLog) callbacks() torrent.Callbacks {
	return torrent.Callbacks{
		CompletedHandshake:           l.handshake,
		ReadExtendedHandshake:        l.extendedHandshake,
		PeerConnClosed:               l.peerClosed,
		PeerConnReadExtensionMessage: []func(torrent.PeerConnReadExtensionMessageEvent){l.metadataMessage},
	}
}

func (l *engineLog) handshake(pc *torrent.PeerConn, hash torrent.InfoHash) {
	id := sha256.Sum256(pc.PeerID[:])
	attrs := append(peerLogAttrs(pc), "peer_key", hex.EncodeToString(id[:8]),
		"extension_bits", hex.EncodeToString(pc.PeerExtensionBytes[:]))
	l.record(hash.HexString(), func(c *discoveryCounters) bool {
		c.handshakes++
		return c.handshakes <= 16
	}, "bt_peer_handshake", attrs...)
}

func (l *engineLog) extendedHandshake(pc *torrent.PeerConn, hs *pp.ExtendedHandshakeMessage) {
	id := pc.Torrent().InfoHash().HexString()
	attrs := append(peerLogAttrs(pc), "client", boundedClient(hs.V),
		"metadata_size", hs.MetadataSize, "supports_metadata", hs.M[pp.ExtensionNameMetadata] != 0,
		"supports_pex", hs.M[pp.ExtensionNamePex] != 0)
	l.record(id, func(c *discoveryCounters) bool {
		c.extended++
		if hs.MetadataSize > 0 && hs.M[pp.ExtensionNameMetadata] != 0 {
			c.metadataOffers++
		}
		return c.extended <= 16 || hs.MetadataSize > 0 && hs.M[pp.ExtensionNameMetadata] != 0 && c.metadataOffers <= 8
	}, "bt_peer_capabilities", attrs...)
}

func (l *engineLog) peerClosed(pc *torrent.PeerConn) {
	if pc.Torrent() == nil {
		return
	}
	l.record(pc.Torrent().InfoHash().HexString(), func(c *discoveryCounters) bool {
		c.closed++
		return false
	}, "bt_peer_closed")
}

func (l *engineLog) metadataMessage(ev torrent.PeerConnReadExtensionMessageEvent) {
	if ev.ExtensionNumber == pp.HandshakeExtendedID {
		return
	}
	name, _, err := ev.PeerConn.LocalLtepProtocolMap.LookupId(ev.ExtensionNumber)
	if err != nil || name != pp.ExtensionNameMetadata {
		return
	}
	var header pp.ExtendedMetadataRequestMsg
	err = bencode.NewDecoder(bytes.NewReader(ev.Payload)).Decode(&header)
	attrs := append(peerLogAttrs(ev.PeerConn), "message_type", int(header.Type),
		"piece", header.Piece, "total_size", header.TotalSize, "message_bytes", len(ev.Payload),
		"header_valid", err == nil)
	l.record(ev.PeerConn.Torrent().InfoHash().HexString(), func(c *discoveryCounters) bool {
		return countMetadata(c, header.Type, err != nil)
	}, "bt_metadata_message", attrs...)
}

func countMetadata(c *discoveryCounters, kind pp.ExtendedMetadataRequestMsgType, malformed bool) bool {
	if malformed {
		c.malformed++
		return c.malformed <= 3
	}
	switch kind {
	case pp.DataMetadataExtensionMsgType:
		c.metadataData++
		return c.metadataData <= 8
	case pp.RequestMetadataExtensionMsgType:
		c.metadataRequests++
		return c.metadataRequests <= 3
	case pp.RejectMetadataExtensionMsgType:
		c.metadataRejects++
		return c.metadataRejects <= 8
	default:
		c.malformed++
		return c.malformed <= 3
	}
}

func boundedClient(value string) string {
	if len(value) > 160 {
		value = value[:160]
	}
	for !utf8.ValidString(value) && len(value) > 0 {
		value = value[:len(value)-1]
	}
	return value
}
