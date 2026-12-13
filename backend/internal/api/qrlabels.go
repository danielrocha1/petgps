package api

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"petgps/internal/security"
)

// Etiqueta de QR Code para a gráfica: o QR aponta para o link público da tag (?s=qr) e, logo abaixo,
// vem o código impresso (para digitar à mão se a câmera não ler) e o número de série.
const (
	qrLabelSize   = 600 // lado do QR em px (≈5 cm a 300 dpi)
	qrLabelFooter = 150 // faixa branca com o código e a série
)

var (
	qrFontsOnce sync.Once
	qrCodeFace  font.Face
	qrSmallFace font.Face
)

func qrFonts() (font.Face, font.Face) {
	qrFontsOnce.Do(func() {
		bold, _ := opentype.Parse(gobold.TTF)
		reg, _ := opentype.Parse(goregular.TTF)
		qrCodeFace, _ = opentype.NewFace(bold, &opentype.FaceOptions{Size: 64, DPI: 72, Hinting: font.HintingFull})
		qrSmallFace, _ = opentype.NewFace(reg, &opentype.FaceOptions{Size: 30, DPI: 72, Hinting: font.HintingFull})
	})
	return qrCodeFace, qrSmallFace
}

// qrLabelPNG desenha o QR do link da tag com o código e a série embaixo.
func qrLabelPNG(url, code, serial string) ([]byte, error) {
	q, err := qrcode.New(url, qrcode.High)
	if err != nil {
		return nil, err
	}
	qrImg := q.Image(qrLabelSize)
	img := image.NewRGBA(image.Rect(0, 0, qrLabelSize, qrLabelSize+qrLabelFooter))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, qrLabelSize, qrLabelSize), qrImg, image.Point{}, draw.Src)

	big, small := qrFonts()
	drawCentered(img, big, strings.ToUpper(code), qrLabelSize-10+64, color.Black)
	drawCentered(img, small, serial, qrLabelSize-10+64+52, color.RGBA{0x55, 0x55, 0x55, 0xff})

	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawCentered(img *image.RGBA, face font.Face, text string, baseline int, c color.Color) {
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face}
	w := d.MeasureString(text).Ceil()
	d.Dot = fixed.P((img.Bounds().Dx()-w)/2, baseline)
	d.DrawString(text)
}

type labelRow struct {
	serial, code, pin, status string
}

// adminBatchQRCodes gera um ZIP com um PNG de QR Code por tag do lote (link + código impresso embaixo)
// e o CSV de etiquetas, pronto para mandar à gráfica.
func (s *Server) adminBatchQRCodes(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	var label string
	if err := s.DB.QueryRow(ctx, `SELECT label FROM tag_batches WHERE id=$1`, id).Scan(&label); err != nil {
		return notFoundIf(err)
	}
	// ?so=estoque: só as tags ainda não ativadas (em estoque central ou disponíveis no parceiro), para reimprimir
	// sem repetir as que já foram vendidas, ativadas ou bloqueadas.
	onlyStock := c.Query("so") == "estoque"
	// ?cores=metade: folhas redondas coloridas, metade das tags disponíveis em rosa (fêmea) e metade em azul (macho).
	half := c.Query("cores") == "metade"
	if half {
		onlyStock = true
	}
	rows, err := s.DB.Query(ctx, `SELECT serial, public_code, activation_pin_enc, status FROM nfc_tags
		WHERE batch_id=$1 AND (NOT $2 OR status IN ('IN_STOCK','AVAILABLE')) ORDER BY serial`, id, onlyStock)
	if err != nil {
		return err
	}
	var tags []labelRow
	for rows.Next() {
		var serial int64
		var code, enc, status string
		if err := rows.Scan(&serial, &code, &enc, &status); err != nil {
			rows.Close()
			return err
		}
		pin, err := s.Signer.OpenPIN(enc)
		if err != nil {
			pin = "ERRO"
		}
		tags = append(tags, labelRow{fmt.Sprintf("PG%07d", serial), code, pin, status})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(tags) == 0 && onlyStock {
		return apiErr(404, "no_stock_tags", "este lote não tem tags em estoque")
	}
	s.audit(c, nil, "tags.qrcodes_exported", "batch", id, map[string]any{"count": len(tags), "only_stock": onlyStock, "half_colors": half})

	name := "qrcodes-" + id[:8]
	if onlyStock {
		name += "-estoque"
	}
	if half {
		name += "-rosa-azul"
	}
	c.Set("Content-Type", "application/zip")
	c.Set("Content-Disposition", `attachment; filename="`+name+`.zip"`)
	if half {
		c.Context().SetBodyStreamWriter(func(bw *bufio.Writer) { s.writeHalfColorsZip(bw, label, tags) })
		return nil
	}
	// Gera e envia aos poucos: um lote de 5.000 tags não precisa caber inteiro na memória.
	c.Context().SetBodyStreamWriter(func(bw *bufio.Writer) {
		zw := zip.NewWriter(bw)
		defer zw.Close()
		for _, t := range tags {
			pngData, err := qrLabelPNG(s.tagURL(t.code, "qr"), security.FormatPublicCode(t.code), t.serial)
			if err != nil {
				return
			}
			// PNG já é comprimido: guarda sem recomprimir.
			f, err := zw.CreateHeader(&zip.FileHeader{Name: "qrcodes/" + t.serial + "_" + security.FormatPublicCode(t.code) + ".png", Method: zip.Store})
			if err != nil {
				return
			}
			if _, err := f.Write(pngData); err != nil {
				return
			}
		}
		// Folha A4 com 48 etiquetas por página, pronta para imprimir.
		sheet := make([]sheetTag, len(tags))
		for i, t := range tags {
			sheet[i] = sheetTag{s.tagURL(t.code, "qr"), strings.ToUpper(security.FormatPublicCode(t.code)), t.serial}
		}
		// A3 (54 por folha) é o que a gráfica pede; A4 (48 por folha) serve para imprimir em casa.
		for _, sh := range []struct {
			name string
			L    sheetLayout
		}{{"qrcodes-a3.pdf", sheetA3}, {"qrcodes-a4.pdf", sheetA4}} {
			if pdf, err := qrSheetPDF(sheet, "PETGPS · "+label, sh.L); err == nil {
				if f, err := zw.CreateHeader(&zip.FileHeader{Name: sh.name, Method: zip.Store}); err == nil {
					_, _ = f.Write(pdf)
				}
			}
		}
		f, err := zw.Create("etiquetas.csv")
		if err != nil {
			return
		}
		w := csv.NewWriter(f)
		_ = w.Write([]string{"serial", "codigo", "url_nfc", "url_qr", "arquivo_qr", "pin_ativacao", "status"})
		for _, t := range tags {
			fc := security.FormatPublicCode(t.code)
			_ = w.Write([]string{t.serial, fc, s.tagURL(t.code, "nfc"), s.tagURL(t.code, "qr"), "qrcodes/" + t.serial + "_" + fc + ".png", t.pin, t.status})
		}
		w.Flush()
		if label != "" {
			if f, err := zw.Create("LEIA-ME.txt"); err == nil {
				fmt.Fprintf(f, "Lote: %s\r\nTags: %d\r\n\r\n"+
					"qrcodes-a3.pdf: arquivo para a gráfica. Folhas A3 (297 x 420 mm) com até 54 QR Codes (6 x 9) de 4 cm cada, sem texto, cada um num quadrado de 4,4 cm com contorno de corte.\r\n"+
					"qrcodes-a4.pdf: para imprimir em casa. Folhas A4 com 48 etiquetas de 28,5 mm (6 x 8) e o código impresso embaixo de cada uma.\r\n"+
					"Imprima em tamanho real (100%%, sem \"ajustar à página\").\r\n"+
					"Cada PNG traz o QR Code do link da tag (com ?s=qr) e, embaixo, o código para digitar à mão e o número de série.\r\n"+
					"O arquivo etiquetas.csv liga cada série ao código, às URLs de NFC e QR e ao PIN de ativação (confidencial: vai na embalagem).\r\n", label, len(tags))
			}
		}
	})
	return nil
}

// writeHalfColorsZip divide as tags ao meio, em ordem de série: a primeira metade sai na folha rosa e a segunda na
// azul, então nenhum código aparece nas duas. Com quantidade ímpar, a que sobra vai para a rosa. A planilha diz a
// cor de cada tag.
func (s *Server) writeHalfColorsZip(w io.Writer, label string, tags []labelRow) {
	zw := zip.NewWriter(w)
	defer zw.Close()
	mid := (len(tags) + 1) / 2
	groups := []struct {
		color, sex string
		tags       []labelRow
	}{{"rosa", "fêmea", tags[:mid]}, {"azul", "macho", tags[mid:]}}

	for _, g := range groups {
		if len(g.tags) == 0 {
			continue // lote com uma tag só: não há folha azul
		}
		sheet := make([]sheetTag, len(g.tags))
		for i, t := range g.tags {
			sheet[i] = sheetTag{url: s.tagURL(t.code, "qr")}
		}
		pdf, err := qrSheetPDF(sheet, "PETGPS · "+label+" · "+g.color, sheetA3Round(ringColors[g.color]))
		if err != nil {
			return
		}
		f, err := zw.CreateHeader(&zip.FileHeader{Name: "qrcodes-a3-" + g.color + ".pdf", Method: zip.Store})
		if err != nil {
			return
		}
		if _, err := f.Write(pdf); err != nil {
			return
		}
	}

	f, err := zw.Create("etiquetas.csv")
	if err != nil {
		return
	}
	cw := csv.NewWriter(f)
	_ = cw.Write([]string{"serial", "codigo", "cor", "sexo", "url_nfc", "url_qr", "pin_ativacao", "status"})
	for _, g := range groups {
		for _, t := range g.tags {
			_ = cw.Write([]string{t.serial, security.FormatPublicCode(t.code), g.color, g.sex, s.tagURL(t.code, "nfc"), s.tagURL(t.code, "qr"), t.pin, t.status})
		}
	}
	cw.Flush()

	if f, err = zw.Create("LEIA-ME.txt"); err != nil {
		return
	}
	fmt.Fprintf(f, "Lote: %s\r\nTags disponíveis: %d (%d rosa, %d azul)\r\n\r\n"+
		"qrcodes-a3-rosa.pdf (fêmeas) e qrcodes-a3-azul.pdf (machos): arquivos para a gráfica. Folhas A3 (297 x 420 mm) com até 54 etiquetas redondas (6 x 9) de 42 mm, com 2 mm entre elas. Cortar na borda de fora do aro.\r\n"+
		"Imprima em tamanho real (100%%, sem \"ajustar à página\").\r\n"+
		"O arquivo etiquetas.csv diz a cor de cada tag e traz o PIN de ativação (confidencial: não mande para a gráfica).\r\n", label, len(tags), mid, len(tags)-mid)
}
