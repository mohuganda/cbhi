package pdf

import (
	"fmt"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"strings"
)

// InsuranceCard produces a compact, printable 5 x 3.2 inch card.
func InsuranceCard(card *model.InsuranceCard) []byte {
	var b strings.Builder
	rect(&b, 0, 0, 360, 230, "1 1 1")
	rect(&b, 0, 180, 360, 50, "0.08 0.22 0.18")
	rect(&b, 0, 176, 360, 4, "0.95 0.36 0.05")
	b.WriteString("1 1 1 rg\n")
	text(&b, 18, 209, 14, true, "CBHF INSURANCE CARD")
	text(&b, 18, 193, 8, false, "Community Based Health Insurance")
	b.WriteString("0.08 0.22 0.18 rg\n")
	cardField(&b, 18, 158, 324, "CARD NO. / MEMBER NUMBER", card.MemberNumber)
	cardField(&b, 18, 120, 324, "NAME OF INSURED", card.InsuredName)
	cardField(&b, 18, 82, 324, "NAME OF PRINCIPAL", card.PrincipalName)
	cardField(&b, 18, 44, 155, "SCHEME", card.SchemeName)
	cardField(&b, 190, 44, 152, "PACKAGE", card.PackageName)
	return documentSized([]string{b.String()}, 360, 230)
}

func cardField(b *strings.Builder, x, y, width float64, label, value string) {
	text(b, x, y, 7, false, label)
	// Fit every character without truncating member or scheme names.
	scale := 100.0
	if estimated := float64(len([]rune(value))) * 7.2; estimated > width {
		scale = width / estimated * 100
	}
	fmt.Fprintf(b, "q BT /F2 12 Tf %.2f Tz %.1f %.1f Td (%s) Tj ET Q\n", scale, x, y-17, escape(value))
}
