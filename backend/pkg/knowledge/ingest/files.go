package ingest

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const maxDecoded = 32 << 20

// SourceText 上传和重新解析共用转换逻辑，原始文件独立保存。
func SourceText(name string, data []byte) (string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".md", ".markdown", ".txt", "":
		if !utf8.Valid(data) {
			return "", fmt.Errorf("请上传 UTF-8 文本")
		}
		return strings.TrimPrefix(string(data), "\ufeff"), nil
	case ".csv", ".xlsx":
		rows, err := TableRows(name, data)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		for i, row := range rows[1:] {
			fmt.Fprintf(&b, "第%d行 ", i+2)
			for j, v := range row {
				fmt.Fprintf(&b, "%s=%s  ", rows[0][j], v)
			}
			b.WriteString("\n\n")
			if b.Len() > maxDecoded {
				return "", fmt.Errorf("表格展开后过大")
			}
		}
		return b.String(), nil
	case ".docx":
		raw, err := officePart(data, "word/document.xml")
		if err != nil {
			return "", err
		}
		d := xml.NewDecoder(bytes.NewReader(raw))
		var b strings.Builder
		for {
			tok, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "t" {
					var text string
					if err := d.DecodeElement(&text, &t); err != nil {
						return "", err
					}
					b.WriteString(text)
				}
			case xml.EndElement:
				if t.Name.Local == "p" {
					b.WriteByte('\n')
				}
			}
		}
		return b.String(), nil
	case ".pdf":
		return extract("pdftotext", data, "-layout", "-", "-")
	case ".jpg", ".jpeg", ".png":
		return extract("tesseract", data, "stdin", "stdout", "-l", "chi_sim+eng")
	default:
		return "", fmt.Errorf("不支持的文件类型 %s", ext)
	}
}

func extract(program string, data []byte, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err = cmd.Start(); err != nil {
		return "", fmt.Errorf("服务器未配置 %s", program)
	}
	body, err := io.ReadAll(io.LimitReader(out, maxDecoded+1))
	if err != nil || len(body) > maxDecoded {
		cancel()
	}
	if wait := cmd.Wait(); wait != nil || err != nil || len(body) > maxDecoded || len(bytes.TrimSpace(body)) == 0 {
		return "", fmt.Errorf("%s 未能提取文字，请检查文件、OCR 语言包或转为文本", program)
	}
	return string(body), nil
}

func officePart(data []byte, path string) ([]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	f, err := z.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxDecoded+1))
	if len(b) > maxDecoded {
		return nil, fmt.Errorf("Office 文件展开后超过 32 MB")
	}
	return b, err
}

func TableRows(name string, data []byte) ([][]string, error) {
	var rows [][]string
	var err error
	if strings.EqualFold(filepath.Ext(name), ".csv") {
		rows, err = csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))).ReadAll()
	} else if strings.EqualFold(filepath.Ext(name), ".xlsx") {
		rows, err = readSheet(data)
	} else {
		return nil, fmt.Errorf("仅支持 CSV 或 XLSX")
	}
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 || len(rows[0]) == 0 {
		return nil, fmt.Errorf("需要表头和数据行")
	}
	seen := map[string]bool{}
	for _, h := range rows[0] {
		if strings.TrimSpace(h) == "" || seen[h] {
			return nil, fmt.Errorf("表头为空或重复")
		}
		seen[h] = true
	}
	return rows, nil
}

// 只读第一张工作表，公式只取文件内已有的缓存值。
func readSheet(data []byte) ([][]string, error) {
	b, err := officePart(data, "xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	type cell struct {
		Ref  string `xml:"r,attr"`
		Type string `xml:"t,attr"`
		V    string `xml:"v"`
		Text string `xml:"is>t"`
	}
	var sheet struct {
		Rows []struct {
			Cells []cell `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err = xml.Unmarshal(b, &sheet); err != nil {
		return nil, err
	}
	var shared struct {
		Items []string `xml:"si>t"`
	}
	var rows [][]string
	for _, row := range sheet.Rows {
		if len(row.Cells) == 0 {
			continue
		}
		var values []string
		for _, c := range row.Cells {
			col := 0
			for _, v := range c.Ref {
				if v < 'A' || v > 'Z' {
					break
				}
				col = col*26 + int(v-'A'+1)
				if col > 1024 {
					return nil, fmt.Errorf("表格列数超限")
				}
			}
			if col == 0 {
				col = len(values) + 1
			}
			if col <= len(values) || col > 1024 || len(rows) > 0 && col > len(rows[0]) {
				return nil, fmt.Errorf("列与表头不一致")
			}
			for len(values) < col-1 {
				values = append(values, "")
			}
			switch c.Type {
			case "inlineStr":
				c.V = c.Text
			case "s":
				if shared.Items == nil {
					raw, err := officePart(data, "xl/sharedStrings.xml")
					if err != nil {
						return nil, err
					}
					if err = xml.Unmarshal(raw, &shared); err != nil {
						return nil, err
					}
				}
				var n int
				if _, err = fmt.Sscan(c.V, &n); err != nil || n < 0 || n >= len(shared.Items) {
					return nil, fmt.Errorf("共享字符串无效")
				}
				c.V = shared.Items[n]
			}
			values = append(values, c.V)
		}
		if len(rows) > 0 {
			if (len(rows)+1)*len(rows[0]) > 1000000 {
				return nil, fmt.Errorf("表格超过一百万格")
			}
			for len(values) < len(rows[0]) {
				values = append(values, "")
			}
		}
		rows = append(rows, values)
	}
	return rows, nil
}
