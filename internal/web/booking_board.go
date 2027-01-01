package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"strings"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/booking"
	"thuantien/internal/delivery"
	"thuantien/internal/money"
)

// Bảng Chờ giao của đơn đặt (specs/005-don-dat câu chuyện 2–6, contracts/man-hinh.md, bản vẽ 12) [BH-06, GH-02,
// GH-03]. Mọi POST gửi v (version thẻ, chuyến hay đơn đặt người dùng thấy): lệch thì 409 kèm bảng mới; nhập sai thì
// 422 kèm khung có câu báo. Thành công trả bảng mới; X-Part, X-Run cho deliveries.js biết thẻ, chuyến để mở lại khung.

func (s *Server) bookingBoardRoutes() {
	s.routeAny("GET /deliveries/part/{id}", boardViewPerms, s.partSheet)
	s.route("POST /deliveries/part/{id}/{act}", auth.PermSell, s.partAct)
	s.route("POST /deliveries/runs", auth.PermSell, s.runNew)
	s.routeAny("GET /deliveries/run/{id}", boardViewPerms, s.runSheet)
	s.route("POST /deliveries/run/{id}/{act}", auth.PermSell, s.runAct)
	s.route("POST /deliveries/booking/{id}/{act}", auth.PermSell, s.bookingAct)
}

// boardVersion là dấu của bảng (R3 của 004): đổi bất cứ gì trên bảng thì đổi.
func boardVersion(b *booking.Board) (string, error) {
	j, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(j)
	return hex.EncodeToString(sum[:12]), nil
}

// ---------- khung thẻ ----------

type sheetLine struct {
	ID         int64
	Name, Unit string
	Qty        string // số trên thẻ
	Max        string // số trên thẻ, dạng ô nhập (dấu chấm)
	Input      string // số đang nhập (lỗi thì giữ số người dùng gõ)
}

type otherPart struct {
	ID          int64
	Label, Col  string
	Goods       string
	SaleOrderID *int64
}

type runInfo struct {
	R       *booking.Run
	Helpers string
	Cards   []runCard
}

type runCard struct {
	ID          int64
	Code, Label string
	Address     string
	Col         string
	Ready       bool
	Goods       string
}

type partView struct {
	P        *booking.Part
	B        *booking.Sheet
	Label    string
	Pickup   bool
	Bar      []barStep
	Badge    string
	Title    string
	RO       bool // chỉ xem (FR-1012): không nút, không ô nhập
	Edit     bool // bảng hàng có ô chọn số
	Lines    []sheetLine
	Others   []otherPart
	Run      *runInfo
	OpenRuns []*booking.Run // chuyến đang soạn: nút "Lên chuyến N"
	M        *booking.Money
	Owe      int64 // còn nợ tính tới hết phần này
	Due      int64 // còn phải trả cả đơn
	Invoices []otherPart
	Log      []logLine
	Error    string
	Notice   string
	Open     string // khối mở sẵn khi lỗi: reduce, notake
	Reason   string
	Refund   string
}

var colLabel = map[string]string{booking.ColOrder: "Đơn đặt", booking.ColPrep: "Soạn hàng", booking.ColRoad: "Đang giao",
	booking.ColDone: "Giao xong"}

func ratInput(r *big.Rat) string {
	if r == nil {
		return "0"
	}
	return strings.TrimRight(strings.TrimRight(r.FloatString(3), "0"), ".")
}

func goodsOf(b *booking.Booking, q map[int64]*big.Rat) []string {
	var out []string
	for _, l := range b.Lines {
		if x := q[l.ID]; x != nil && x.Sign() > 0 {
			out = append(out, l.Name+" · "+qtyText(x)+" "+l.Unit)
		}
	}
	return out
}

func (s *Server) partView(r *http.Request, id int64) (*partView, error) {
	ctx := r.Context()
	p, err := booking.GetPart(ctx, s.DB, id)
	if err != nil {
		return nil, err
	}
	if p.Col == booking.ColGone {
		return nil, booking.ErrNotFound
	}
	b, err := booking.GetSheet(ctx, s.DB, p.BookingID)
	if err != nil {
		return nil, err
	}
	v := &partView{P: p, B: b, Pickup: b.Method == "pickup"}
	all, err := booking.Parts(ctx, s.DB, b.ID)
	if err != nil {
		return nil, err
	}
	for i, x := range all {
		lbl := ""
		if len(all) > 1 {
			lbl = "phần " + strconv.Itoa(i+1)
		}
		if x.ID == p.ID {
			v.Label = lbl
			continue
		}
		v.Others = append(v.Others, otherPart{ID: x.ID, Label: lbl, Col: colLabel[x.Col], Goods: strings.Join(goodsOf(b.Booking, x.Qty), ", ")})
	}
	steps := []string{"Đơn đặt", "Soạn hàng", "Đang giao", "Giao xong"}
	cur := map[string]int{booking.ColOrder: 0, booking.ColPrep: 1, booking.ColRoad: 2, booking.ColDone: 3}[p.Col]
	if v.Pickup {
		steps, cur = []string{"Đơn đặt", "Soạn hàng", "Khách đã lấy"}, min(cur, 2)
	}
	for i, l := range steps {
		bs := barStep{Label: l}
		if i < cur {
			bs.Cls = "done"
		} else if i == cur {
			bs.Cls, v.Badge = "cur", l
		}
		v.Bar = append(v.Bar, bs)
	}
	v.Title = map[string]string{booking.ColOrder: "Hàng của đơn đặt · chọn món đi trước",
		booking.ColPrep: "Hàng của thẻ · chọn món, số lượng để tách hoặc lên xe", booking.ColRoad: "Hàng trên xe · nhập số giao được",
		booking.ColDone: "Hàng đã giao"}[p.Col]
	v.Edit = p.Col != booking.ColDone
	for _, l := range b.Lines {
		q := p.Qty[l.ID]
		if q == nil || q.Sign() <= 0 {
			continue
		}
		v.Lines = append(v.Lines, sheetLine{ID: l.ID, Name: l.Name, Unit: l.Unit, Qty: qtyText(q), Max: ratInput(q), Input: ratInput(q)})
	}
	if p.RunID != nil {
		if v.Run, err = s.runInfo(r, *p.RunID); err != nil {
			return nil, err
		}
	}
	if p.Col == booking.ColPrep && p.RunID == nil && !v.Pickup {
		rows, err := s.DB.Query(ctx, `SELECT id FROM runs WHERE step = 'prep' ORDER BY no`)
		if err != nil {
			return nil, err
		}
		var ids []int64
		for rows.Next() {
			var x int64
			if err := rows.Scan(&x); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, x)
		}
		rows.Close()
		for _, x := range ids {
			run, err := booking.GetRun(ctx, s.DB, x)
			if err != nil {
				return nil, err
			}
			v.OpenRuns = append(v.OpenRuns, run)
		}
	}
	if v.M, err = booking.GetMoney(ctx, s.DB, b.ID); err != nil {
		return nil, err
	}
	v.Due = max(v.M.Total-v.M.Paid-v.M.Other, 0)
	upTo := v.M.Delivered
	if p.Col != booking.ColDone {
		if p.SaleOrderID == nil { // chưa có hóa đơn: tính tiền phần này theo đơn giá dòng
			for _, l := range b.Lines {
				if q := p.Qty[l.ID]; q != nil && l.Qty.Sign() > 0 {
					a := new(big.Rat).Mul(big.NewRat(l.Amount, 1), q)
					a.Quo(a, l.Qty)
					f, _ := a.Float64()
					upTo += int64(f + 0.5)
				}
			}
		}
	}
	v.Owe = max(min(upTo, v.M.Total)-v.M.Paid-v.M.Other, 0) // cùng cách với thẻ (booking.oweBase)
	rows, err := s.DB.Query(ctx, `SELECT id, code FROM sale_orders WHERE booking_id = $1 AND status <> 'cancelled' ORDER BY part_no`, b.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o otherPart
		var soid int64
		if err := rows.Scan(&soid, &o.Label); err != nil {
			rows.Close()
			return nil, err
		}
		o.SaleOrderID = &soid
		v.Invoices = append(v.Invoices, o)
	}
	rows.Close()
	var done []otherPart
	for _, inv := range v.Invoices { // chỉ hóa đơn của phần đã giao mới trả hàng được
		var col string
		if err := s.DB.QueryRow(ctx, `SELECT col FROM parts WHERE sale_order_id = $1`, *inv.SaleOrderID).Scan(&col); err == nil && col == booking.ColDone {
			done = append(done, inv)
		}
	}
	v.Invoices = done
	v.Log = []logLine{{Text: "Lập đơn đặt", At: b.CreatedAt, By: b.CreatedByName}}
	for _, et := range []struct {
		t  audit.EntityType
		id int64
	}{{audit.Part, p.ID}, {audit.Booking, b.ID}} {
		rs, err := audit.List(ctx, s.DB, et.t, et.id)
		if err != nil {
			return nil, err
		}
		for _, x := range rs {
			if x.Action == audit.Create {
				continue
			}
			v.Log = append(v.Log, logLine{Text: partLogText(x), At: x.At, By: x.ActorName})
		}
	}
	return v, nil
}

var partFieldLabel = map[string]string{"col": "Cột", "ready": "Soạn xong", "run": "Chuyến", "signed": "Đã nhận liên ký",
	"reduce": "Bớt hàng", "no_take": "Khách không lấy", "status": "Đơn đặt"}

func partLogText(x audit.Row) string {
	name := partFieldLabel[x.Field]
	if name == "" {
		name = x.Field
	}
	old, nw := x.OldText(), x.NewText()
	if c, ok := colLabel[nw]; ok {
		nw = c
	}
	if c, ok := colLabel[old]; ok {
		old = c
	}
	switch {
	case old == "" && nw == "":
		return name
	case old == "":
		return name + ": " + nw
	}
	return name + ": " + old + " → " + nw
}

func (s *Server) runInfo(r *http.Request, id int64) (*runInfo, error) {
	ctx := r.Context()
	run, err := booking.GetRun(ctx, s.DB, id)
	if err != nil {
		return nil, err
	}
	ri := &runInfo{R: run}
	var hs []string
	rows, err := s.DB.Query(ctx, `SELECT c.name FROM run_helpers h JOIN employees c ON c.id = h.courier_id WHERE h.run_id = $1 ORDER BY c.name`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		hs = append(hs, n)
	}
	rows.Close()
	ri.Helpers = strings.Join(hs, ", ")
	books := map[int64]*booking.Booking{}
	for _, pid := range run.Parts {
		p, err := booking.GetPart(ctx, s.DB, pid)
		if err != nil {
			return nil, err
		}
		b := books[p.BookingID]
		if b == nil {
			if b, err = booking.Get(ctx, s.DB, p.BookingID); err != nil {
				return nil, err
			}
			books[p.BookingID] = b
		}
		all, err := booking.Parts(ctx, s.DB, b.ID)
		if err != nil {
			return nil, err
		}
		lbl := ""
		for i, x := range all {
			if x.ID == p.ID && len(all) > 1 {
				lbl = "phần " + strconv.Itoa(i+1)
			}
		}
		ri.Cards = append(ri.Cards, runCard{ID: p.ID, Code: b.Code, Label: lbl, Address: b.Address, Col: colLabel[p.Col],
			Ready: p.Ready, Goods: strings.Join(goodsOf(b, p.Qty), " · ")})
	}
	return ri, nil
}

func (s *Server) renderPart(w http.ResponseWriter, r *http.Request, status int, id int64, fix func(*partView)) {
	v, err := s.partView(r, id)
	if errors.Is(err, booking.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc thẻ", err)
		return
	}
	if fix != nil {
		fix(v)
	}
	if v.RO = boardReadOnly(r); v.RO {
		v.Edit = false
	}
	s.renderBlock(w, r, status, "deliveries", "deliv_part", "", v)
}

func (s *Server) partSheet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderPart(w, r, http.StatusOK, id, nil)
}

// pickQ đọc các ô q[dòng] của form: số 0 hay để trống = không chọn món đó (keepZero: giữ số 0, như giao thiếu).
func pickQ(f map[string][]string, keepZero bool) (map[int64]*big.Rat, map[int64]string, error) {
	q, raw := map[int64]*big.Rat{}, map[int64]string{}
	for k, vs := range f {
		if !strings.HasPrefix(k, "q[") || !strings.HasSuffix(k, "]") || len(vs) == 0 {
			continue
		}
		id, err := strconv.ParseInt(k[2:len(k)-1], 10, 64)
		if err != nil {
			return nil, nil, &booking.InputError{Msg: "Món không đúng"}
		}
		raw[id] = vs[0]
		v := strings.TrimSpace(vs[0])
		if v == "" {
			v = "0"
		}
		n, err := parseQty(v)
		if err != nil {
			return nil, raw, &booking.InputError{Msg: "Số lượng: " + err.Error()}
		}
		if n.Sign() == 0 && !keepZero {
			continue
		}
		q[id] = n
	}
	return q, raw, nil
}

// actDone trả lời một thao tác trên bảng: thành công thì bảng mới (X-Part, X-Run theo ids); thẻ, chuyến đổi ở máy
// khác thì 409 kèm bảng; nhập sai thì fail(câu báo) (422 kèm khung).
func (s *Server) actDone(w http.ResponseWriter, r *http.Request, err error, fail func(msg string), part, run int64) {
	var ie *booking.InputError
	var de *delivery.InputError
	var fe *auth.ForbiddenError
	switch {
	case err == nil:
		if part != 0 {
			w.Header().Set("X-Part", strconv.FormatInt(part, 10))
		}
		if run != 0 {
			w.Header().Set("X-Run", strconv.FormatInt(run, 10))
		}
		s.renderBoard(w, r, http.StatusOK, "")
	case errors.Is(err, booking.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.Is(err, booking.ErrStale):
		s.renderBoard(w, r, http.StatusConflict, "Thẻ vừa đổi ở máy khác; bảng đã cập nhật")
	case errors.Is(err, booking.ErrNeedCrew):
		fail(err.Error())
	case errors.As(err, &ie):
		fail(ie.Msg)
	case errors.As(err, &de):
		fail(de.Msg)
	default:
		s.serverError(w, "đơn đặt trên bảng", err)
	}
}

func formV(r *http.Request) int {
	v, _ := strconv.Atoi(r.PostForm.Get("v"))
	return v
}

// partAct: POST /deliveries/part/{id}/{act}.
func (s *Server) partAct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	ctx, u, now, ver, f := r.Context(), currentUser(r), s.Now(), formV(r), r.PostForm
	act := r.PathValue("act")
	q, raw, qerr := pickQ(f, act == "short")
	var out *booking.Part
	var run int64
	open := ""
	err := qerr
	if err == nil {
		switch act {
		case "move":
			if len(raw) == 0 {
				q = nil // không gửi ô số: cả thẻ
			} else if len(q) == 0 {
				err = &booking.InputError{Msg: "Chọn ít nhất một món"}
				break
			}
			out, err = booking.Move(ctx, s.DB, u, now, id, ver, f.Get("to"), q)
		case "ready":
			err = booking.Ready(ctx, s.DB, u, now, id, ver)
		case "back":
			var p *booking.Part
			if p, err = booking.GetPart(ctx, s.DB, id); err == nil {
				if p.Col == booking.ColDone {
					err = booking.BackDone(ctx, s.DB, u, now, id, ver)
				} else {
					err = booking.Back(ctx, s.DB, u, now, id, ver)
				}
			}
		case "pickup":
			if len(q) == 0 {
				q = nil
			}
			out, err = booking.Pickup(ctx, s.DB, u, now, id, ver, q)
		case "deliver":
			err = booking.Deliver(ctx, s.DB, u, now, id, ver)
		case "short":
			err = booking.Short(ctx, s.DB, u, now, id, ver, q)
		case "sign":
			err = booking.Sign(ctx, s.DB, u, now, id, ver)
		case "run":
			var to int64
			if f.Get("run") != "new" {
				if to, err = strconv.ParseInt(f.Get("run"), 10, 64); err != nil {
					err = &booking.InputError{Msg: "Chuyến không đúng"}
					break
				}
			}
			if len(q) == 0 {
				q = nil
			}
			if out, err = booking.SplitToRun(ctx, s.DB, u, now, id, ver, to, q); err == nil && out.RunID != nil {
				run = *out.RunID
			}
		case "unrun":
			err = booking.Unrun(ctx, s.DB, u, now, id, ver)
		case "reduce":
			open = "reduce"
			in := booking.ReduceInput{Qty: q, Reason: strings.TrimSpace(f.Get("reason")), RefundMethod: f.Get("refund_method"),
				RefundAccountID: formAcct(f, "bank_account")}
			if in.Refund, err = refundOf(f.Get("refund")); err == nil {
				err = booking.Reduce(ctx, s.DB, u, now, id, ver, in)
			}
		default:
			http.NotFound(w, r)
			return
		}
	}
	part := id
	if out != nil {
		part = out.ID
	}
	s.actDone(w, r, err, func(msg string) {
		s.renderPart(w, r, http.StatusUnprocessableEntity, id, func(v *partView) {
			v.Error, v.Open, v.Reason, v.Refund = msg, open, f.Get("reason"), f.Get("refund")
			for i := range v.Lines {
				if x, ok := raw[v.Lines[i].ID]; ok {
					v.Lines[i].Input = x
				}
			}
		})
	}, part, run)
}

func refundOf(s string) (int64, error) {
	if strings.TrimSpace(s) == "" {
		return 0, nil
	}
	n, err := parseMoney(s)
	if err != nil {
		return 0, &booking.InputError{Msg: "Tiền hoàn: " + err.Error()}
	}
	if n == nil {
		return 0, nil
	}
	return *n, nil
}

// parseRefs đọc parts = "id:version" (thẻ đã chọn trên bảng).
func parseRefs(vs []string) ([]booking.PartRef, error) {
	var out []booking.PartRef
	for _, x := range vs {
		a, b, ok := strings.Cut(x, ":")
		id, e1 := strconv.ParseInt(a, 10, 64)
		v, e2 := strconv.Atoi(b)
		if !ok || e1 != nil || e2 != nil {
			return nil, &booking.InputError{Msg: "Thẻ chọn không đúng"}
		}
		out = append(out, booking.PartRef{ID: id, Version: v})
	}
	if len(out) == 0 {
		return nil, &booking.InputError{Msg: "Chọn ít nhất một thẻ"}
	}
	return out, nil
}

func (s *Server) msgFail(w http.ResponseWriter, r *http.Request) func(string) {
	return func(msg string) {
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "deliveries", "deliv_msg", "", msg)
	}
}

// runNew: POST /deliveries/runs, parts[] → chuyến mới (Xếp lên xe mới).
func (s *Server) runNew(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	refs, err := parseRefs(r.PostForm["parts"])
	var run int64
	if err == nil {
		var x *booking.Run
		if x, err = booking.NewRun(r.Context(), s.DB, currentUser(r), s.Now(), refs); err == nil {
			run = x.ID
		}
	}
	s.actDone(w, r, err, s.msgFail(w, r), 0, run)
}

// ---------- khung chuyến ----------

type runView struct {
	*runInfo
	Bar      []barStep
	Badge    string
	NotReady int
	Crew     *assignView
	Error    string
	RO       bool // chỉ xem (FR-1012)
}

func (s *Server) renderRun(w http.ResponseWriter, r *http.Request, status int, id int64, form *assignView, msg string) {
	ri, err := s.runInfo(r, id)
	if errors.Is(err, booking.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc chuyến", err)
		return
	}
	v := &runView{runInfo: ri, Error: msg}
	cur := map[string]int{"prep": 0, "road": 1, "done": 2}[ri.R.Step]
	for i, l := range []string{"Soạn hàng", "Đang giao", "Xong"} {
		bs := barStep{Label: l}
		if i < cur {
			bs.Cls = "done"
		} else if i == cur {
			bs.Cls, v.Badge = "cur", l
		}
		v.Bar = append(v.Bar, bs)
	}
	for _, c := range ri.Cards {
		if c.Col == colLabel[booking.ColPrep] && !c.Ready {
			v.NotReady++
		}
	}
	if v.Crew, err = s.runCrew(r, ri.R, form); err != nil {
		s.serverError(w, "đọc xe, người", err)
		return
	}
	if msg == booking.ErrNeedCrew.Error() { // Xe đi thiếu người: báo trong khối, con trỏ ở ô thiếu đầu tiên (tiêu chí 3.8)
		v.Error, v.Crew.Error = "", msg
		switch {
		case ri.R.Method == "outside":
			v.Crew.Focus = "carrier"
		case ri.R.VehicleID == nil:
			v.Crew.Focus = "vehicle"
		default:
			v.Crew.Focus = "driver"
		}
	}
	v.RO = boardReadOnly(r)
	s.renderBlock(w, r, status, "deliveries", "deliv_run", "", v)
}

// runCrew dựng khối Người đi giao của chuyến (như 004 crewView) theo form (nil = theo chuyến).
func (s *Server) runCrew(r *http.Request, run *booking.Run, form *assignView) (*assignView, error) {
	ctx := r.Context()
	v := form
	if v == nil || v.Method == "" {
		saved := v != nil && v.Saved
		v = &assignView{Saved: saved, Method: run.Method, Carrier: run.Carrier, Helpers: map[int64]bool{}}
		if run.VehicleID != nil {
			v.Vehicle = *run.VehicleID
		}
		if run.DriverID != nil {
			v.Driver = *run.DriverID
		}
		for _, h := range run.Helpers {
			v.Helpers[h] = true
		}
		if run.CarrierFee != nil {
			v.Fee = money.Format(*run.CarrierFee)
		}
	}
	v.Done = run.Step != "prep"
	all, err := delivery.Vehicles(ctx, s.DB, false)
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		if x.Active || run.VehicleID != nil && *run.VehicleID == x.ID {
			v.Vehicles = append(v.Vehicles, x)
		}
	}
	people, err := delivery.Couriers(ctx, s.DB, false)
	if err != nil {
		return nil, err
	}
	on := map[int64]bool{}
	if run.DriverID != nil {
		on[*run.DriverID] = true
	}
	for _, h := range run.Helpers {
		on[h] = true
	}
	for _, x := range people {
		if x.Active || on[x.ID] {
			v.Couriers = append(v.Couriers, x)
		}
	}
	v.Carriers, err = delivery.CarrierNames(ctx, s.DB)
	return v, err
}

func (s *Server) runSheet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderRun(w, r, http.StatusOK, id, nil, "")
}

// runAct: POST /deliveries/run/{id}/{act}: add (parts[]), crew (lưu ngay, trả khung chuyến), go, back, break.
func (s *Server) runAct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	ctx, u, now, ver, f := r.Context(), currentUser(r), s.Now(), formV(r), r.PostForm
	fail := func(msg string) { s.renderRun(w, r, http.StatusUnprocessableEntity, id, nil, msg) }
	var err error
	run := id
	switch r.PathValue("act") {
	case "add":
		var refs []booking.PartRef
		if refs, err = parseRefs(f["parts"]); err == nil {
			err = booking.AddToRun(ctx, s.DB, u, now, id, ver, refs)
		}
		fail = s.msgFail(w, r)
	case "crew":
		in := delivery.AssignInput{Method: f.Get("method"), Carrier: f.Get("carrier")}
		form := &assignView{Method: in.Method, Carrier: in.Carrier, Fee: f.Get("fee"), Helpers: map[int64]bool{}}
		err = func() error {
			var err error
			if in.VehicleID, err = optRef(f.Get("vehicle")); err != nil {
				return &delivery.InputError{Msg: "Xe không đúng"}
			}
			if in.DriverID, err = optRef(f.Get("driver")); err != nil {
				return &delivery.InputError{Msg: "Tài xế không đúng"}
			}
			for _, h := range f["helpers"] {
				n, err := strconv.ParseInt(h, 10, 64)
				if err != nil {
					return &delivery.InputError{Msg: "Phụ không đúng"}
				}
				in.Helpers = append(in.Helpers, n)
				form.Helpers[n] = true
			}
			if v := strings.TrimSpace(f.Get("fee")); v != "" {
				if in.CarrierFee, err = parseMoney(v); err != nil {
					return &delivery.InputError{Msg: "Xe thu: " + err.Error()}
				}
			}
			return booking.SetCrew(ctx, s.DB, u, now, id, ver, in)
		}()
		if in.VehicleID != nil {
			form.Vehicle = *in.VehicleID
		}
		if in.DriverID != nil {
			form.Driver = *in.DriverID
		}
		if err == nil {
			s.renderRun(w, r, http.StatusOK, id, &assignView{Saved: true}, "")
			return
		}
		fail = func(msg string) {
			form.Error = msg
			s.renderRun(w, r, http.StatusUnprocessableEntity, id, form, "")
		}
	case "go":
		err = booking.Go(ctx, s.DB, u, now, id, ver)
	case "back":
		err = booking.BackRun(ctx, s.DB, u, now, id, ver)
	case "break":
		err, run = booking.BreakRun(ctx, s.DB, u, now, id, ver), 0
	default:
		http.NotFound(w, r)
		return
	}
	s.actDone(w, r, err, fail, 0, run)
}

// ---------- tiền của đơn đặt ----------

// bookingAct: POST /deliveries/booking/{id}/{act}: pay (phiếu thu), notake (khách không lấy); v = version đơn đặt,
// part = thẻ đang mở (để vẽ lại khung thẻ).
func (s *Server) bookingAct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	ctx, u, now, ver, f := r.Context(), currentUser(r), s.Now(), formV(r), r.PostForm
	part, _ := strconv.ParseInt(f.Get("part"), 10, 64)
	open := ""
	fail := s.msgFail(w, r)
	if part != 0 {
		fail = func(msg string) {
			s.renderPart(w, r, http.StatusUnprocessableEntity, part, func(v *partView) {
				v.Error, v.Open, v.Reason, v.Refund = msg, open, f.Get("reason"), f.Get("refund")
			})
		}
	}
	var err error
	switch r.PathValue("act") {
	case "pay":
		in := booking.PayInput{Method: f.Get("method"), Note: strings.TrimSpace(f.Get("note")), BankAccountID: formAcct(f, "bank_account")}
		var amt *int64
		if amt, err = parseMoney(f.Get("amount")); err != nil {
			err = &booking.InputError{Msg: "Số tiền: " + err.Error()}
		} else {
			if amt != nil {
				in.Amount = *amt
			}
			var code string
			if code, err = booking.Pay(ctx, s.DB, u, now, id, ver, in); err == nil && part != 0 {
				s.renderPart(w, r, http.StatusOK, part, func(v *partView) {
					v.Notice = "Đã lập phiếu thu " + code + " " + money.Format(in.Amount)
				})
				return
			}
		}
	case "notake":
		open = "notake"
		in := booking.NoTakeInput{Reason: strings.TrimSpace(f.Get("reason")), RefundMethod: f.Get("refund_method"),
			RefundAccountID: formAcct(f, "bank_account")}
		if in.Refund, err = refundOf(f.Get("refund")); err == nil {
			err = booking.NoTake(ctx, s.DB, u, now, id, ver, in)
		}
	default:
		http.NotFound(w, r)
		return
	}
	s.actDone(w, r, err, fail, 0, 0)
}
