package images

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// Fetcher tải nội dung ảnh từ link ngoài (nhập file, FR-038). Test dùng bản giả, không ra mạng.
type Fetcher interface {
	Fetch(ctx context.Context, link string) ([]byte, error)
}

// FetchParallel là số link tải cùng lúc khi nhập file.
const FetchParallel = 8

// HTTPFetcher tải bằng net/http: chờ tối đa Timeout (0 = 20 giây), đọc tối đa MaxBytes. Không tải
// từ địa chỉ trong máy, mạng nội bộ (kể cả khi chuyển hướng tới đó), trừ khi AllowPrivate (test).
type HTTPFetcher struct {
	Client       *http.Client
	Timeout      time.Duration
	AllowPrivate bool
}

var errPrivate = errors.New("địa chỉ trong mạng nội bộ, không được tải")

// publicOnly chặn kết nối tới địa chỉ không công khai, kiểm ở lúc nối (sau khi phân giải tên).
func publicOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return errPrivate
	}
	ip := ap.Addr().Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return errPrivate
	}
	return nil
}

var publicClient = &http.Client{Transport: &http.Transport{
	Proxy:               nil,
	DialContext:         (&net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}).DialContext,
	TLSHandshakeTimeout: 10 * time.Second,
	MaxIdleConnsPerHost: FetchParallel,
}}

func (f *HTTPFetcher) Fetch(ctx context.Context, link string) ([]byte, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("link ảnh không đúng (phải bắt đầu bằng http:// hoặc https://)")
	}
	timeout := f.Timeout
	if timeout == 0 {
		timeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, errors.New("link ảnh không đúng")
	}
	client := f.Client
	if client == nil {
		client = publicClient
		if f.AllowPrivate {
			client = http.DefaultClient
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errPrivate) {
			return nil, errPrivate
		}
		if ctx.Err() != nil {
			return nil, errors.New("hết thời gian chờ tải ảnh")
		}
		return nil, errors.New("không kết nối được tới chỗ chứa ảnh")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("chỗ chứa ảnh không trả ảnh (mã %d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("hết thời gian chờ tải ảnh")
		}
		return nil, errors.New("tải ảnh bị đứt giữa chừng")
	}
	if len(data) > MaxBytes {
		return nil, ErrTooBig
	}
	return data, nil
}
