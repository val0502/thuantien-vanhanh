// Lệnh capnhat-nganhang tải lại danh sách ngân hàng VietQR vào internal/vietqr/banks.json (specs/009-so-quy
// câu chuyện 7.3). Người làm phần mềm chạy từ thư mục gốc: go run ./tools/capnhat-nganhang
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

const src = "https://api.vietqr.io/v2/banks"

type row struct {
	BIN               string `json:"bin"`
	Code              string `json:"code"`
	ShortName         string `json:"shortName"`
	Name              string `json:"name"`
	TransferSupported int    `json:"transferSupported"`
}

type bank struct {
	BIN   string `json:"bin"`
	Code  string `json:"code"`
	Short string `json:"short"`
	Name  string `json:"name"`
	QR    bool   `json:"qr"`
}

func main() {
	if err := run("internal/vietqr/banks.json"); err != nil {
		fmt.Fprintln(os.Stderr, "capnhat-nganhang:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	c := &http.Client{Timeout: 30 * time.Second}
	resp, err := c.Get(src)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s trả %s", src, resp.Status)
	}
	var body struct {
		Data []row `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return err
	}
	if len(body.Data) < 20 {
		return fmt.Errorf("chỉ có %d ngân hàng, không ghi đè", len(body.Data))
	}
	list := make([]bank, 0, len(body.Data))
	for _, r := range body.Data {
		list = append(list, bank{r.BIN, r.Code, r.ShortName, r.Name, r.TransferSupported == 1})
	}
	b, err := json.MarshalIndent(list, "", "")
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("đã ghi %d ngân hàng vào %s\n", len(list), out)
	return nil
}
