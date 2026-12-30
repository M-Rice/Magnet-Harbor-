package main

import (
	"bufio"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
	"io"
	"os"
	"strings"
)

func passwordHash() error {
	fmt.Fprint(os.Stderr, "输入管理员密码（至少 12 字节，不超过 72 字节）： ")
	var b []byte
	var e error
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, e = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
	} else {
		var text string
		text, e = bufio.NewReader(os.Stdin).ReadString('\n')
		if e == io.EOF {
			e = nil
		}
		b = []byte(strings.TrimRight(text, "\r\n"))
	}
	if e != nil {
		return e
	}
	if len(b) < 12 || len(b) > 72 {
		return fmt.Errorf("密码长度需为 12～72 字节")
	}
	hashed, e := bcrypt.GenerateFromPassword(b, bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	fmt.Println(string(hashed))
	return nil
}
