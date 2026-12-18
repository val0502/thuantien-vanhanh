package web

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/settings"
)

// Trang thiết lập bán hàng (specs/002-ban-hang-tai-quay câu chuyện 8, contracts/man-hinh.md). Trang tạm:
// biểu mẫu trơn; mở từ trang chính (menu làm ở đợt giao diện).

func (s *Server) settingsRoutes() {
	s.route("GET /settings/sales", auth.PermSell, s.settingsPage)
	s.route("POST /settings/sales", auth.PermAdmin, s.settingsSave)
}

type settingsField struct {
	settings.Item
	Error string
}

type settingsData struct {
	Fields  []settingsField
	CanEdit bool
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) {
	items, err := settings.Items(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	s.render(w, r, http.StatusOK, "settings_sales", "Thiết lập bán hàng",
		settingsData{Fields: buildSettingsFields(items, nil, nil), CanEdit: auth.Can(currentUser(r), auth.PermAdmin)})
}

// buildSettingsFields ghép thiết lập với chữ đã gõ (form, nếu có) và lỗi từng ô.
func buildSettingsFields(items []settings.Item, form map[string][]string, errs map[string]string) []settingsField {
	fields := make([]settingsField, len(items))
	for i, it := range items {
		if v, ok := form[it.Key]; ok && len(v) > 0 {
			it.Value = v[0]
		}
		fields[i] = settingsField{Item: it, Error: errs[it.Key]}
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
	errs := map[string]string{}
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		for _, k := range settings.Keys() {
			if _, ok := r.PostForm[k]; !ok {
				continue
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
		s.render(w, r, http.StatusUnprocessableEntity, "settings_sales", "Thiết lập bán hàng",
			settingsData{Fields: buildSettingsFields(items, r.PostForm, errs), CanEdit: true})
		return
	case err != nil:
		s.serverError(w, "lưu thiết lập", err)
		return
	}
	s.saved(w, r, "Đã lưu thiết lập bán hàng", "/settings/sales")
}
