package ingest

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestSourceText(t *testing.T) {
	archive := func(parts map[string]string) []byte {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for path, text := range parts {
			f, err := z.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = f.Write([]byte(text)); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	doc := archive(map[string]string{"word/document.xml": `<document><p><t>资料</t><t>内容</t></p></document>`})
	sheet := archive(map[string]string{
		"xl/sharedStrings.xml":     `<sst><si><t>名称</t></si><si><t>金额</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row><c r="A2" t="inlineStr"><is><t>样本</t></is></c><c r="B2"><v>102.3</v></c></row></sheetData></worksheet>`,
	})
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{{"a.docx", doc, "资料内容"}, {"b.xlsx", sheet, "金额=102.3"}, {"c.csv", []byte("名称,金额\nA,10"), "金额=10"}} {
		text, err := SourceText(tc.name, tc.data)
		if err != nil || !strings.Contains(text, tc.want) {
			t.Fatalf("%s %q %v", tc.name, text, err)
		}
	}
	if _, err := TableRows("a.csv", []byte("A,A\n1,2")); err == nil {
		t.Fatal("重复表头应报错")
	}
}
