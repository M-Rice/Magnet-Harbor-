import fs from "node:fs/promises";

/** Records an original synthetic WebM so browser tests need no public torrent. */
export async function recordFixture(page, target) {
  const encoded = await page.evaluate(async () => {
    const canvas = document.createElement("canvas");
    canvas.width = 320;
    canvas.height = 180;
    const context = canvas.getContext("2d");
    const stream = canvas.captureStream(12);
    const chunks = [];
    const recorder = new MediaRecorder(stream, {
      mimeType: "video/webm;codecs=vp8",
      videoBitsPerSecond: 700000,
    });
    const result = new Promise((resolve) => {
      recorder.ondataavailable = (event) => chunks.push(event.data);
      recorder.onstop = async () => {
        const bytes = new Uint8Array(await new Blob(chunks).arrayBuffer());
        let raw = "";
        for (let i = 0; i < bytes.length; i += 16384)
          raw += String.fromCharCode(...bytes.subarray(i, i + 16384));
        resolve(btoa(raw));
      };
    });
    let frame = 0;
    const timer = setInterval(() => {
      const pixels = context.createImageData(320, 180);
      for (let i = 0; i < pixels.data.length; i += 4) {
        const shade = Math.floor(Math.random() * 65);
        pixels.data[i] = shade;
        pixels.data[i + 1] = shade + 35;
        pixels.data[i + 2] = shade + 45;
        pixels.data[i + 3] = 255;
      }
      context.putImageData(pixels, 0, 0);
      context.fillStyle = "#64e0c2";
      context.font = "bold 23px sans-serif";
      context.fillText("MAGNET HARBOR", 35, 83);
      context.fillStyle = "#edf4f7";
      context.font = "13px monospace";
      context.fillText("LOCAL PLAYBACK TEST / " + ++frame, 42, 110);
    }, 83);
    recorder.start(100);
    await new Promise((resolve) => setTimeout(resolve, 8000));
    clearInterval(timer);
    recorder.stop();
    stream.getTracks().forEach((track) => track.stop());
    return result;
  });
  await fs.writeFile(target, Buffer.from(encoded, "base64"));
}
