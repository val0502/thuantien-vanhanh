package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
)

// Ngừng, xóa nhiều hàng đã chọn (T095; spec "Bảng danh sách hàng" đợt C, tiêu chí 8, 9; contracts/
// man-hinh.md POST /products/bulk/…): hỏi lại trước, đồng ý thì làm từng hàng theo đúng luật từng hàng.
func (s *Server) bulkRoutes() {
	s.route("POST /products/bulk/discontinue", auth.PermEditCatalog, s.bulkAction(bulkDiscontinue))
	s.route("POST /products/bulk/delete", auth.PermEditCatalog, s.bulkAction(bulkDelete))
}

type bulkKind string

const (
	bulkDiscontinue bulkKind = "discontinue"
	bulkDelete      bulkKind = "delete"
)

// bulkItem là một hàng trong bước hỏi lại: lý do bị từ chối, hoặc hàng chế biến bị ảnh hưởng.
type bulkItem struct {
	catalog.Brief
	Reason string
	Users  []catalog.MaterialUser
}

// bulkView là bước hỏi lại (template bulk_confirm).
type bulkView struct {
	Kind    bulkKind
	Path    string
	Total   int
	IDs     []int64
	Do      []bulkItem // sẽ làm
	Warn    []bulkItem // ngừng nguyên liệu của hàng chế biến còn kinh doanh (vẫn ngừng)
	Refused []bulkItem
}

// bulkShow: mỗi danh sách ở bước hỏi lại liệt kê tối đa chừng này hàng (chọn cả danh mục thì rất dài).
const bulkShow = 20

// ShowRefused, ShowWarn: phần đầu của danh sách để liệt kê; MoreRefused, MoreWarn: số hàng còn lại.
func (v bulkView) ShowRefused() []bulkItem { return head(v.Refused) }
func (v bulkView) ShowWarn() []bulkItem    { return head(v.Warn) }
func (v bulkView) MoreRefused() int        { return max(len(v.Refused)-bulkShow, 0) }
func (v bulkView) MoreWarn() int           { return max(len(v.Warn)-bulkShow, 0) }

func head(items []bulkItem) []bulkItem { return items[:min(len(items), bulkShow)] }

func (v bulkView) Verb() string {
	if v.Kind == bulkDelete {
		return "xóa"
	}
	return "ngừng kinh doanh"
}

// maxBulk: số hàng tối đa một lần (cả danh mục khoảng 2.400 hàng).
const maxBulk = 10000

// bulkIDs đọc các `id` (mã số hàng) gửi lên, bỏ trùng, giữ thứ tự.
func bulkIDs(r *http.Request) ([]int64, error) {
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	vals := r.PostForm["id"]
	if len(vals) == 0 {
		return nil, errors.New("chưa chọn hàng nào")
	}
	if len(vals) > maxBulk {
		return nil, fmt.Errorf("chọn quá %d hàng", maxBulk)
	}
	seen := map[int64]bool{}
	var out []int64
	for _, v := range vals {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("mã số hàng không đúng: %q", v)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// bulkPlan xét từng hàng như làm từng hàng: hàng nào làm được, hàng nào bị từ chối và vì sao.
func (s *Server) bulkPlan(r *http.Request, kind bulkKind, ids []int64) (bulkView, error) {
	ctx := r.Context()
	v := bulkView{Kind: kind, Path: "/products/bulk/" + string(kind), Total: len(ids), IDs: ids}
	briefs, err := catalog.Briefs(ctx, s.DB, ids)
	if err != nil {
		return v, err
	}
	picked := map[int64]bool{}
	for _, id := range ids {
		picked[id] = true
	}
	for _, id := range ids {
		b, ok := briefs[id]
		it := bulkItem{Brief: b}
		switch {
		case !ok:
			it.Code, it.Reason = fmt.Sprintf("#%d", id), "không còn hàng này"
		case b.Deleted:
			it.Reason = "đã xóa"
		case kind == bulkDiscontinue && b.Status == catalog.StatusDiscontinued:
			it.Reason = "đã ngừng kinh doanh"
		}
		if it.Reason != "" {
			v.Refused = append(v.Refused, it)
			continue
		}
		if kind == bulkDelete {
			reasons, err := catalog.DeleteBlockers(ctx, s.DB, id)
			if err != nil {
				return v, err
			}
			if len(reasons) > 0 {
				it.Reason = strings.Join(reasons, "; ")
				v.Refused = append(v.Refused, it)
				continue
			}
		} else {
			users, err := catalog.MaterialUsers(ctx, s.DB, id)
			if err != nil {
				return v, err
			}
			for _, u := range users {
				// Hàng chế biến cũng được chọn để ngừng trong lượt này thì không cần cảnh báo (review T095).
				if u.Status == catalog.StatusActive && !picked[u.ID] {
					it.Users = append(it.Users, u)
				}
			}
			if len(it.Users) > 0 {
				v.Warn = append(v.Warn, it)
			}
		}
		v.Do = append(v.Do, it)
	}
	return v, nil
}

func (s *Server) bulkAction(kind bulkKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ids, err := bulkIDs(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		v, err := s.bulkPlan(r, kind, ids)
		if err != nil {
			s.serverError(w, "xét hàng đã chọn", err)
			return
		}
		if r.PostFormValue("confirm") != "1" {
			title := fmt.Sprintf("%s %d hàng?", upperFirst(v.Verb()), v.Total)
			if isHX(r) {
				s.renderBlock(w, r, http.StatusOK, "bulk_confirm", "body", title, v)
				return
			}
			s.render(w, r, http.StatusOK, "bulk_confirm", title, v)
			return
		}
		// Làm từng hàng, mỗi hàng một giao dịch như làm từng hàng (kiểm lại lúc làm: có thể đã đổi từ lúc hỏi).
		done := 0
		refused := append([]bulkItem(nil), v.Refused...)
		for _, it := range v.Do {
			err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
				if kind == bulkDelete {
					return catalog.DeleteProduct(r.Context(), tx, op(r), it.ID)
				}
				_, err := catalog.Discontinue(r.Context(), tx, op(r), it.ID, true)
				return err
			})
			var iu *catalog.InUseError
			switch {
			case err == nil:
				done++
			case errors.As(err, &iu):
				it.Reason = strings.Join(iu.Reasons, "; ")
				refused = append(refused, it)
			case errors.Is(err, catalog.ErrDeleted) || errors.Is(err, catalog.ErrNotFound):
				it.Reason = "không còn hàng này"
				refused = append(refused, it)
			default:
				// Lỗi máy chủ giữa chừng: dừng, nhưng vẫn báo đã làm bao nhiêu và cho bảng nạp lại (các hàng
				// trước đã xong, mỗi hàng một giao dịch; review T095).
				s.Log.Error(v.Verb()+" nhiều hàng", "id", it.ID, "err", err)
				s.saved(w, r, bulkMessage(v.Verb(), done, refused)+" Dừng giữa chừng vì lỗi máy chủ, các hàng còn lại chưa làm.", "/products")
				return
			}
		}
		s.saved(w, r, bulkMessage(v.Verb(), done, refused), "/products")
	}
}

// bulkMessage là lời báo kết quả: đã làm bao nhiêu hàng, hàng nào không làm được (tối đa 5, còn lại đếm).
func bulkMessage(verb string, done int, refused []bulkItem) string {
	msg := fmt.Sprintf("Đã %s %d hàng.", verb, done)
	if len(refused) == 0 {
		return msg
	}
	var parts []string
	for i, it := range refused {
		if i == 5 {
			parts = append(parts, fmt.Sprintf("và %d hàng khác", len(refused)-5))
			break
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", it.Code, it.Reason))
	}
	return fmt.Sprintf("%s Không %s được %d hàng: %s.", msg, verb, len(refused), strings.Join(parts, ", "))
}

func upperFirst(s string) string {
	for i, r := range s {
		return strings.ToUpper(string(r)) + s[i+len(string(r)):]
	}
	return s
}
