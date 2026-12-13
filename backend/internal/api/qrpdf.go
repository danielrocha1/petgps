package api

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strconv"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// Folhas de etiquetas quadradas com o QR Code de cada tag, para a gráfica.
// O QR é desenhado em vetor (retângulos), então sai nítido em qualquer impressora. Dentro do quadrado (contorno
// cinza fino, guia de corte) vai só o QR, com 2 mm de margem branca (zona de silêncio) em volta.
// Fontes padrão do PDF (Helvetica), sem embutir arquivo de fonte.
const (
	mmPt     = 72 / 25.4
	textBand = 4 * mmPt // faixa abaixo do quadrado com o código (só nas folhas que mostram o código)
	codeSize = 7.5
)

// sheetLayout: papel, grade e tamanhos. cell = lado do quadrado; qr = lado do QR; pitchX/pitchY = distância
// entre o início de uma etiqueta e a próxima; showCode = imprime o código abaixo do quadrado.
type sheetLayout struct {
	w, h           float64
	cols, rows     int
	cell, qr       float64
	pitchX, pitchY float64
	showCode       bool
	ring           *ringStyle // etiqueta redonda: aro e QR coloridos no lugar do quadrado de corte
}

// ringStyle: aro da etiqueta redonda. O diâmetro externo é o cell da folha e é também a linha de corte.
type ringStyle struct {
	width   float64
	r, g, b float64 // 0 a 1
}

var (
	// A4 para imprimir em casa: 48 por folha, QR de 24,5 mm com o código embaixo.
	sheetA4 = sheetLayout{w: 210 * mmPt, h: 297 * mmPt, cols: 6, rows: 8, cell: 28.5 * mmPt, qr: 24.5 * mmPt, pitchX: 33 * mmPt, pitchY: 34 * mmPt, showCode: true}
	// A3 para a gráfica: QR de 4 cm de altura, sem texto; quadrados de 44 mm encostados (um corte serve aos dois lados), 54 por folha.
	sheetA3 = sheetLayout{w: 297 * mmPt, h: 420 * mmPt, cols: 6, rows: 9, cell: 44 * mmPt, qr: 40 * mmPt, pitchX: 44 * mmPt, pitchY: 44 * mmPt}
)

// Cores do aro e do QR: rosa (fêmeas) mais escuro que o da arte da pata, para o QR ler bem com pouca luz; azul (machos) igual ao da arte.
var ringColors = map[string]ringStyle{
	"rosa": {width: 1.5 * mmPt, r: 0.839, g: 0.094, b: 0.435},
	"azul": {width: 1.5 * mmPt, r: 0.008, g: 0.263, b: 0.722},
}

// sheetA3Round: A3 para a gráfica com etiquetas redondas de 42 mm e aro colorido, 54 por folha, 2 mm entre elas.
// O QR é quadrado dentro do círculo: com 25,5 mm de lado os cantos ficam a 1,5 mm do aro.
func sheetA3Round(ring ringStyle) sheetLayout {
	L := sheetA3
	L.cell, L.qr, L.ring = 42*mmPt, 25.5*mmPt, &ring
	return L
}

type sheetTag struct {
	url, code, serial string
}

// qrSheetPDF monta o PDF de etiquetas na folha L; footer aparece no rodapé de cada página.
func qrSheetPDF(tags []sheetTag, footer string, L sheetLayout) ([]byte, error) {
	sheetW, sheetH, sheetCols, sheetRows := L.w, L.h, L.cols, L.rows
	perSheet := sheetCols * sheetRows
	pages := (len(tags) + perSheet - 1) / perSheet
	if pages == 0 {
		pages = 1
	}
	var out bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	// 1 catálogo, 2 árvore de páginas, 3 e 4 fontes; depois, para cada página, o objeto da página e o conteúdo.
	kids := make([]string, pages)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 5+2*i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pages))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")

	cellSize, qrSide := L.cell, L.qr
	band := 0.0
	if L.showCode {
		band = textBand
	}
	marginX := (sheetW - (float64(sheetCols-1)*L.pitchX + cellSize)) / 2
	marginY := (sheetH - (float64(sheetRows-1)*L.pitchY + cellSize + band)) / 2
	for pg := 0; pg < pages; pg++ {
		var c bytes.Buffer
		start := pg * perSheet
		for i := 0; i < perSheet; i++ {
			col, row := i%sheetCols, i/sheetCols
			x := marginX + float64(col)*L.pitchX
			top := sheetH - marginY - float64(row)*L.pitchY // borda de cima da etiqueta (PDF conta y de baixo para cima)
			if start+i >= len(tags) {
				break // última folha: sem contornos vazios
			}
			if L.ring != nil {
				drawRing(&c, x+cellSize/2, top-cellSize/2, cellSize/2, *L.ring)
			} else { // guia de corte
				fmt.Fprintf(&c, "0.6 G 0.4 w %s %s %s %s re S\n", f2(x), f2(top-cellSize), f2(cellSize), f2(cellSize))
			}
			t := tags[start+i]
			if L.ring != nil { // QR na cor do aro
				fmt.Fprintf(&c, "%.3f %.3f %.3f rg\n", L.ring.r, L.ring.g, L.ring.b)
			} else {
				c.WriteString("0 g\n")
			}
			// só o QR dentro do quadrado, centralizado
			if err := drawQR(&c, t.url, x+(cellSize-qrSide)/2, top-(cellSize-qrSide)/2, qrSide); err != nil {
				return nil, err
			}
			if L.showCode { // código fora do quadrado, logo abaixo
				code := pdfText(t.code)
				fmt.Fprintf(&c, "0 g BT /F1 %s Tf %s %s Td (%s) Tj ET\n", f2(codeSize), f2(x+(cellSize-textWidth(code, codeSize, true))/2), f2(top-cellSize-codeSize-1), code)
			}
		}
		if footer != "" {
			fmt.Fprintf(&c, "0.45 g BT /F2 7 Tf %s %s Td (%s) Tj ET\n", f2(marginX), f2(marginY/2), pdfText(fmt.Sprintf("%s · página %d de %d", footer, pg+1, pages)))
		}
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		zw.Write(c.Bytes())
		zw.Close()
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>", f2(sheetW), f2(sheetH), 6+2*pg))
		obj(fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", z.Len(), z.Bytes()))
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes(), nil
}

// drawRing desenha o aro por dentro do círculo de raio radius (PDF não tem círculo: são quatro curvas de Bézier).
func drawRing(c *bytes.Buffer, cx, cy, radius float64, s ringStyle) {
	r := radius - s.width/2
	k := r * 0.5523
	fmt.Fprintf(c, "%.3f %.3f %.3f RG %s w %s %s m\n", s.r, s.g, s.b, f2(s.width), f2(cx+r), f2(cy))
	for _, p := range [][6]float64{
		{cx + r, cy + k, cx + k, cy + r, cx, cy + r},
		{cx - k, cy + r, cx - r, cy + k, cx - r, cy},
		{cx - r, cy - k, cx - k, cy - r, cx, cy - r},
		{cx + k, cy - r, cx + r, cy - k, cx + r, cy},
	} {
		fmt.Fprintf(c, "%s %s %s %s %s %s c\n", f2(p[0]), f2(p[1]), f2(p[2]), f2(p[3]), f2(p[4]), f2(p[5]))
	}
	c.WriteString("h S\n")
}

// drawQR desenha o QR em vetor, na cor de preenchimento já definida: cada sequência horizontal de módulos pretos vira um retângulo.
func drawQR(c *bytes.Buffer, url string, x, top, qrSide float64) error {
	q, err := qrcode.New(url, qrcode.High)
	if err != nil {
		return err
	}
	q.DisableBorder = true // a margem branca da etiqueta já serve de zona de silêncio
	bm := q.Bitmap()
	m := qrSide / float64(len(bm))
	for r, line := range bm {
		y := top - float64(r+1)*m
		for x0 := 0; x0 < len(line); {
			if !line[x0] {
				x0++
				continue
			}
			x1 := x0
			for x1 < len(line) && line[x1] {
				x1++
			}
			// leve sobreposição evita frestas brancas entre módulos em alguns leitores de PDF
			fmt.Fprintf(c, "%s %s %s %s re\n", f2(x+float64(x0)*m), f2(y), f2(float64(x1-x0)*m+0.02), f2(m+0.02))
			x0 = x1
		}
	}
	c.WriteString("f\n")
	return nil
}

func f2(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

// pdfText converte para WinAnsi (o que as fontes padrão entendem) e escapa os caracteres especiais do PDF.
func pdfText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteByte(byte(r))
		case r == '—':
			b.WriteByte(0x97)
		case r == '–':
			b.WriteByte(0x96)
		case r >= 32 && r < 127, r >= 160 && r <= 255:
			b.WriteByte(byte(r))
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

// Larguras (1/1000 em) da Helvetica para os caracteres de código e série, para centralizar o texto.
var helvBold = map[byte]int{'-': 333, 'A': 722, 'B': 722, 'C': 722, 'D': 722, 'E': 667, 'F': 611, 'G': 778, 'H': 722, 'I': 278, 'J': 556, 'K': 722,
	'L': 611, 'M': 833, 'N': 722, 'O': 778, 'P': 667, 'Q': 778, 'R': 722, 'S': 667, 'T': 611, 'U': 722, 'V': 667, 'W': 944, 'X': 667, 'Y': 667, 'Z': 611}
var helv = map[byte]int{'-': 333, 'G': 778, 'P': 667}

func textWidth(s string, size float64, bold bool) float64 {
	w := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch >= '0' && ch <= '9':
			w += 556
		case bold && helvBold[ch] > 0:
			w += helvBold[ch]
		case !bold && helv[ch] > 0:
			w += helv[ch]
		default:
			w += 667
		}
	}
	return float64(w) * size / 1000
}
