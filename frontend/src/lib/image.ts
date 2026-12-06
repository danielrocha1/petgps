// Reduz fotos no navegador antes do envio: lado maior com até MAX px, JPEG com qualidade QUALITY.
// Fotos de celular (4000 px, 3–8 MB) caem para ~150–300 KB, o que deixa o envio rápido e a
// página pública do pet leve para quem a abre pela tag no 4G.
// createImageBitmap aplica a orientação EXIF da câmera, então a foto não sai deitada.
// Se o navegador não conseguir ler o arquivo (ex.: HEIC), envia o original e o servidor decide.
const MAX = 1280;
const QUALITY = 0.82;

export async function shrinkPhoto(file: File): Promise<File> {
  try {
    const bmp = await createImageBitmap(file, { imageOrientation: "from-image" });
    const scale = Math.min(1, MAX / Math.max(bmp.width, bmp.height));
    const w = Math.round(bmp.width * scale), h = Math.round(bmp.height * scale);
    const canvas = document.createElement("canvas");
    canvas.width = w; canvas.height = h;
    const ctx = canvas.getContext("2d");
    if (!ctx) return file;
    ctx.fillStyle = "#fff"; // PNG com transparência vira fundo branco no JPEG
    ctx.fillRect(0, 0, w, h);
    ctx.drawImage(bmp, 0, 0, w, h);
    bmp.close();
    const blob = await new Promise<Blob | null>((ok) => canvas.toBlob(ok, "image/jpeg", QUALITY));
    if (!blob || blob.size >= file.size) return file; // já era pequena: mantém a original
    return new File([blob], file.name.replace(/\.[^.]+$/, "") + ".jpg", { type: "image/jpeg" });
  } catch {
    return file;
  }
}
