package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/settings"
)

// ⚙ Thiết lập cửa hàng: tab Bán hàng (specs/002-ban-hang-tai-quay câu chuyện 8) và tab Cửa hàng: tên, địa chỉ,
// điện thoại in trên hóa đơn, tài khoản nhận chuyển khoản (specs/007-tai-khoan-phan-quyen câu chuyện 7).

func (s *Server) settingsRoutes() {
	s.route("GET /settings/sales", auth.PermSell, s.settingsPage)
	s.route("POST /settings/sales", auth.PermAdmin, s.settingsSave)
	s.route("GET /settings/store", auth.PermSell, s.settingsPage) // xem được như tab Bán hàng (002 câu chuyện 8.1)
	s.route("POST /settings/store", auth.PermAdmin, s.settingsSave)
}

// storeTab: thiết lập là của tab Cửa hàng (store.*, bank.*); còn lại ở tab Bán hàng.
func storeTab(key string) bool {
	return strings.HasPrefix(key, "store.") || strings.HasPrefix(key, "bank.")
}

// settingsTab là tab của đường dẫn đang mở: true = Cửa hàng.
func settingsTab(r *http.Request) (store bool, path, title string) {
	if r.URL.Path == "/settings/store" {
		return true, "/settings/store", "Thiết lập cửa hàng"
	}
	return false, "/settings/sales", "Thiết lập bán hàng"
}

type settingsField struct {
	settings.Item
	Error string
}

type settingsData struct {
	Fields  []settingsField
	CanEdit bool
	Store   bool // tab Cửa hàng
	Action  string
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) {
	items, err := settings.Items(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	store, path, title := settingsTab(r)
	s.render(w, r, http.StatusOK, "settings_sales", title,
		settingsData{Fields: buildSettingsFields(items, nil, nil, store), CanEdit: auth.Can(currentUser(r), auth.PermAdmin), Store: store, Action: path})
}

// buildSettingsFields ghép thiết lập với chữ đã gõ (form, nếu có) và lỗi từng ô.
// Chỉ lấy thiết lập của tab đang mở (store: tab Cửa hàng).
func buildSettingsFields(items []settings.Item, form map[string][]string, errs map[string]string, store bool) []settingsField {
	var fields []settingsField
	for _, it := range items {
		if storeTab(it.Key) != store || strings.HasPrefix(it.Key, "bank.") || strings.HasPrefix(it.Key, "cash.") {
			continue // bank.*: thay bằng tab Tài khoản ngân hàng (009 plan mục 9), chỉ còn để chuyển một lần; cash.*: tab Sổ quỹ
		}
		if v, ok := form[it.Key]; ok && len(v) > 0 {
			it.Value = v[0]
		}
		fields = append(fields, settingsField{Item: it, Error: errs[it.Key]})
	}
	return fields
}

var errInvalidSettings = errors.New("có thiết lập sai")

// settingsSave lưu mọi ô gửi lên trong một giao dịch: một ô sai thì không đổi ô nào (422, báo từng ô,
// giữ chữ đã gõ). Ô giá trị như cũ không ghi nhật ký (settings.Set).
func (s *Server) settingsSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	u := currentUser(r)
	store, path, title := settingsTab(r)
	errs := map[string]string{}
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		for _, k := range settings.Keys() {
			if _, ok := r.PostForm[k]; !ok || storeTab(k) != store || strings.HasPrefix(k, "cash.") {
				continue // ô của tab khác: bỏ qua
			}
			if err := settings.Set(r.Context(), tx, u, k, r.PostForm.Get(k)); err != nil {
				var ve *settings.ValidationError
				if !errors.As(err, &ve) {
					return err // không có quyền, lỗi cơ sở dữ liệu: không báo như lỗi ô
				}
				errs[k] = ve.Msg
			}
		}
		if len(errs) > 0 {
			return errInvalidSettings
		}
		return nil
	})
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
		return
	case errors.Is(err, errInvalidSettings):
		items, ierr := settings.Items(r.Context(), s.DB)
		if ierr != nil {
			s.serverError(w, "đọc thiết lập", ierr)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, "settings_sales", title,
			settingsData{Fields: buildSettingsFields(items, r.PostForm, errs, store), CanEdit: true, Store: store, Action: path})
		return
	case err != nil:
		s.serverError(w, "lưu thiết lập", err)
		return
	}
	s.saved(w, r, "Đã lưu "+strings.ToLower(title[:1])+title[1:], path)
}
