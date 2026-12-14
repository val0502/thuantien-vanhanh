package images

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Store là kho ảnh trong thư mục Dir: <khóa>/s.jpg, <khóa>/l.jpg.
type Store struct {
	Dir string
}

// Sizes là các cỡ ảnh trong kho.
var Sizes = map[string]bool{"s": true, "l": true}

func (s Store) path(key, size string) (string, error) {
	if !ValidKey(key) || !Sizes[size] {
		return "", errors.New("ảnh không có")
	}
	return filepath.Join(s.Dir, key, size+".jpg"), nil
}

// Has: kho đã có đủ 2 cỡ của ảnh key.
func (s Store) Has(key string) bool {
	for size := range Sizes {
		p, err := s.path(key, size)
		if err != nil {
			return false
		}
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// keyLocks: mỗi khóa ảnh một khóa ghi. Hai link khác nhau có thể cùng một ảnh và được cất cùng lúc;
// trên Windows, đổi tên chồng lên tệp đang được đổi tên có thể lỗi.
var keyLocks sync.Map

// Put cất 2 cỡ của img. Ghi tệp tạm rồi đổi tên, nên không bao giờ có tệp ghi dở. Kho đã có ảnh này
// thì thôi (cùng khóa là cùng nội dung).
func (s Store) Put(img *Image) error {
	if !ValidKey(img.Key) {
		return errors.New("khóa ảnh sai")
	}
	l, _ := keyLocks.LoadOrStore(filepath.Join(s.Dir, img.Key), &sync.Mutex{})
	mu := l.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	if s.Has(img.Key) {
		return nil
	}
	dir := filepath.Join(s.Dir, img.Key)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for size, data := range map[string][]byte{"s": img.Small, "l": img.Large} {
		tmp, err := os.CreateTemp(dir, size+".*.tmp")
		if err != nil {
			return err
		}
		_, werr := tmp.Write(data)
		cerr := tmp.Close()
		if werr == nil {
			werr = cerr
		}
		if werr == nil {
			werr = os.Rename(tmp.Name(), filepath.Join(dir, size+".jpg"))
		}
		if werr != nil {
			os.Remove(tmp.Name())
			return werr
		}
	}
	return nil
}

// Open mở một cỡ của ảnh key để đọc (người gọi đóng).
func (s Store) Open(key, size string) (*os.File, error) {
	p, err := s.path(key, size)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}
