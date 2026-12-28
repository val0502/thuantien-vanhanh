package web

import (
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/booking"
	"thuantien/internal/delivery"
	"thuantien/internal/money"
	"thuantien/internal/sales"
)

// Trang Chờ giao (specs/004-giao-hang câu chuyện 2, 3; bản vẽ 9 tab B; contracts/man-hinh.md) [GH-02, GH-04].
// Mọi thao tác trả lại bảng (htmx) để deliveries.js thay bảng; form thường thì về /deliveries.

func (s *Server) deliveryRoutes() {
	// Xem: Bán hàng, hoặc Xem danh mục (thủ kho) chỉ xem (specs/010-bao-cao FR-1012); thao tác: Bán hàng.
	s.routeAny("GET /deliveries", boardViewPerms, s.deliveriesPage)
	s.routeAny("GET /deliveries/board", boardViewPerms, s.deliveriesBoard)
	s.route("GET /deliveries/{trip}", auth.PermSell, s.tripDetail)
	s.route("POST /deliveries/{trip}/step", auth.PermSell, s.tripStep)
	s.route("POST /deliveries/{trip}/undo", auth.PermSell, s.tripUndo)
	s.route("POST /deliveries/{trip}/move", auth.PermSell, s.tripMove)
	s.route("POST /deliveries/{trip}/assign", auth.PermSell, s.tripAssign)
	s.route("POST /deliveries/{trip}/carrier-fee", auth.PermSell, s.tripCarrierFee)
	s.route("POST /deliveries/{trip}/signed", auth.PermSell, s.tripSigned)
	s.bookingBoardRoutes()
}

// boardViewPerms: xem bảng Chờ giao, khung thẻ, khung chuyến.
var boardViewPerms = []auth.Perm{auth.PermSell, auth.PermView}

// boardReadOnly: người xem không có Bán hàng thì chỉ xem.
func boardReadOnly(r *http.Request) bool { return !auth.Can(currentUser(r), auth.PermSell) }

type boardData struct {
	RO    bool
	B     *booking.Board
	V     string
	Error string
}

func (s *Server) boardData(r *http.Request, msg string) (*boardData, error) {
	b, err := booking.GetBoard(r.Context(), s.DB, s.Now())
	if err != nil {
		return nil, err
	}
	ro := boardReadOnly(r)
	if ro {
		markReadOnly(b)
	}
	v, err := boardVersion(b)
	if err != nil {
		return nil, err
	}
	return &boardData{RO: ro, B: b, V: v, Error: msg}, nil
}

// markReadOnly đánh dấu mọi thẻ, khung chuyến chỉ xem (mẫu bỏ nút, bỏ kéo thả).
func markReadOnly(b *booking.Board) {
	mark := func(cs []booking.Card) {
		for i := range cs {
			cs[i].ReadOnly = true
			if cs[i].Legacy != nil {
				cs[i].Legacy.ReadOnly = true
			}
		}
	}
	for i := range b.Cols {
		mark(b.Cols[i].Cards)
		for j := range b.Cols[i].Runs {
			b.Cols[i].Runs[j].ReadOnly = true
			mark(b.Cols[i].Runs[j].Cards)
		}
	}
}

func (s *Server) deliveriesPage(w http.ResponseWriter, r *http.Request) {
	d, err := s.boardData(r, "")
	if err != nil {
		s.serverError(w, "đọc bảng Chờ giao", err)
		return
	}
	if wantXLSX(r) {
		s.exportBoard(w, r, d.B)
		return
	}
	s.render(w, r, http.StatusOK, "deliveries", "Chờ giao", d)
}

// deliveriesBoard: GET /deliveries/board?v=, 204 khi phiên bản chưa đổi (R3), đổi thì bảng mới.
func (s *Server) deliveriesBoard(w http.ResponseWriter, r *http.Request) {
	d, err := s.boardData(r, "")
	if err != nil {
		s.serverError(w, "đọc bảng Chờ giao", err)
		return
	}
	if d.V == r.URL.Query().Get("v") {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "deliveries", "deliv_board", "", d)
}

func (s *Server) renderBoard(w http.ResponseWriter, r *http.Request, status int, msg string) {
	d, err := s.boardData(r, msg)
	if err != nil {
		s.serverError(w, "đọc bảng Chờ giao", err)
		return
	}
	s.renderBlock(w, r, status, "deliveries", "deliv_board", "", d)
}

// logLine là một dòng lịch sử của chuyến trong khung chi tiết.
type logLine struct {
	Text string
	At   time.Time
	By   string
	Undo bool
}

var stepOrder = map[string]int{"Chờ soạn": 0, "Đã soạn": 1, "Đang giao": 2, "Tới nơi": 3, "Đã giao": 4, "Đã giao (nhập bù)": 4,
	delivery.StepLabelPickup: 4}

var fieldLabel = map[string]string{"vehicle": "Xe", "driver": "Tài xế", "helpers": "Phụ", "carrier": "Người chở",
	"carrier_fee": "Xe thu", "method": "Cách giao", "address": "Địa chỉ giao", "receiver": "Người nhận",
	"phone": "Số điện thoại", "ship_date": "Ngày giao", "note": "Ghi chú giao"}

func tripLog(t *delivery.Trip, o *sales.Order) []logLine {
	out := []logLine{{Text: "Lập đơn", At: o.CreatedAt, By: o.Seller}}
	for _, r := range t.Log {
		l := logLine{At: r.At, By: r.ActorName}
		switch r.Field {
		case "step":
			l.Text = r.NewText()
			if stepOrder[r.NewText()] < stepOrder[r.OldText()] {
				l.Text, l.Undo = "Lùi về "+r.NewText(), true
			}
		case "signed":
			l.Text = "Đã nhận liên ký"
		case "goods_gone":
			l.Text = r.NewText()
		default:
			old, nw := r.OldText(), r.NewText()
			if old == "" {
				old = "—"
			}
			if nw == "" {
				nw = "—"
			}
			l.Text = fieldLabel[r.Field] + ": " + old + " → " + nw
		}
		out = append(out, l)
	}
	return out
}

// barStep là một ô của thanh bước trong khung chi tiết (câu chuyện 8 tiêu chí 1): Cls "done" (đã qua), "cur".
type barStep struct{ Label, Cls string }

// nextView là dữ liệu của nút bước kế tiếp (mẫu deliv_next, dùng chung với thẻ).
type nextView struct {
	Step, Method string
	Arrived      bool
}

type tripView struct {
	Next    nextView
	Crew    *assignView // khối Người đi giao (không có ở chuyến hẹn lấy)
	Bar     []barStep
	Badge   string // nhãn bước đang ở
	DayText string // "Giao hôm nay 25/12"
	T       *delivery.Trip
	O       *sales.Order
	Goods   []string // hàng còn phải giao: hàng đơn trừ hàng trả, cộng hàng mới của phiếu đổi trả
	Log     []logLine
	PhuXe   int64
	Fee     string
	Error   string
	Notice  string
}

func (s *Server) tripView(r *http.Request, id int64) (*tripView, error) {
	t, err := delivery.Get(r.Context(), s.DB, id)
	if err != nil {
		return nil, err
	}
	o, err := sales.Get(r.Context(), s.DB, t.OrderID)
	if err != nil {
		return nil, err
	}
	v := &tripView{T: t, O: o, Log: tripLog(t, o)}
	for _, l := range o.Lines {
		if left := leftQty(l); left.Sign() > 0 {
			v.Goods = append(v.Goods, l.ProductName+" · "+qtyText(left)+" "+l.UnitName)
		}
	}
	for _, ref := range o.Returns {
		ret, err := sales.GetReturn(r.Context(), s.DB, ref.ID)
		if err != nil {
			return nil, err
		}
		for _, l := range ret.NewLines {
			if left := leftQty(l); left.Sign() > 0 {
				v.Goods = append(v.Goods, l.ProductName+" · "+qtyText(left)+" "+l.UnitName+" (đổi "+ret.Code+")")
			}
		}
	}
	for _, c := range o.Charges {
		if strings.HasPrefix(strings.ToLower(c.Name), "phụ xe") {
			v.PhuXe += c.Amount
		}
	}
	if t.CarrierFee != nil {
		v.Fee = money.Format(*t.CarrierFee)
	}
	steps, cur := []string{"Chờ soạn", "Đã soạn", "Đang giao", "Tới nơi", "Giao xong"}, 0
	switch t.Seen() {
	case "prepared":
		cur = 1
	case "on_road":
		cur = 2
	case "arrived":
		cur = 3
	case "delivered":
		cur = 4
	}
	v.Next = nextView{Step: t.Step, Method: t.Info.Method, Arrived: t.ArrivedAt != nil}
	v.Badge = delivery.StepLabel(t.Seen())
	if t.Info.Method == "pickup" {
		steps = []string{"Chờ soạn", "Đã soạn", delivery.StepLabelPickup}
		cur = min(cur, 2)
		if t.Step == "delivered" {
			v.Badge = delivery.StepLabelPickup
		}
	}
	for i, l := range steps {
		b := barStep{Label: l}
		if i < cur {
			b.Cls = "done"
		} else if i == cur {
			b.Cls = "cur"
		}
		v.Bar = append(v.Bar, b)
	}
	day, now := t.Info.Date, s.Now().In(vnZone)
	v.DayText = "Giao " + day.Format("02/01")
	if day.Year() == now.Year() && day.YearDay() == now.YearDay() {
		v.DayText = "Giao hôm nay " + day.Format("02/01")
	}
	return v, nil
}

func (s *Server) renderTrip(w http.ResponseWriter, r *http.Request, status int, id int64, msg, notice string) {
	v, err := s.tripView(r, id)
	if errors.Is(err, delivery.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc chuyến", err)
		return
	}
	v.Error, v.Notice = msg, notice
	if v.T.Info.Method != "pickup" {
		if v.Crew, err = s.crewView(r, v, nil); err != nil {
			s.serverError(w, "đọc xe, người", err)
			return
		}
	}
	s.renderBlock(w, r, status, "deliveries", "deliv_detail", "", v)
}

func (s *Server) tripDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "trip")
	if !ok {
		return
	}
	s.renderTrip(w, r, http.StatusOK, id, "", "")
}

// assignView là khối Người đi giao của khung chi tiết (câu chuyện 8 tiêu chí 4): lựa chọn (xe, người còn dùng,
// cộng người đang gán) và giá trị đang chọn. Saved: vừa lưu ("✓ Đã lưu"); Focus: ô thiếu đầu tiên khi Xe đi
// thiếu người (vehicle, driver, carrier); Done: chuyến đã giao, chỉ còn Xe thu.
type assignView struct {
	Saved    bool
	Focus    string
	Done     bool
	T        *delivery.Trip
	Method   string
	Vehicles []delivery.Vehicle
	Couriers []delivery.Courier
	Carriers []string
	Vehicle  int64
	Driver   int64
	Helpers  map[int64]bool
	Carrier  string
	Fee      string
	PhuXe    int64
	Then     string // bước bấm tiếp sau khi lưu (on_road: mở từ nút Xe đi)
	Error    string
}

// renderAssign vẽ khung chi tiết của chuyến id, khối Người đi giao theo form (nil = theo chuyến) kèm câu báo của
// form (Error) hoặc "✓ Đã lưu" (Saved).
func (s *Server) renderAssign(w http.ResponseWriter, r *http.Request, status int, id int64, then string, form *assignView) {
	tv, err := s.tripView(r, id)
	if errors.Is(err, delivery.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc chuyến", err)
		return
	}
	if tv.Crew, err = s.crewView(r, tv, form); err != nil {
		s.serverError(w, "đọc xe, người", err)
		return
	}
	tv.Crew.Then = then
	s.renderBlock(w, r, status, "deliveries", "deliv_detail", "", tv)
}

// crewView dựng khối Người đi giao của tv theo form (nil = theo chuyến).
func (s *Server) crewView(r *http.Request, tv *tripView, form *assignView) (*assignView, error) {
	ctx := r.Context()
	var err error
	t := tv.T
	v := form
	if v == nil || v.Method == "" { // theo chuyến (Saved: vừa lưu xong)
		saved := v != nil && v.Saved
		v = &assignView{Saved: saved, Method: t.Info.Method, Carrier: t.Carrier, Fee: tv.Fee, Helpers: map[int64]bool{}}
		if t.VehicleID != nil {
			v.Vehicle = *t.VehicleID
		}
		if t.DriverID != nil {
			v.Driver = *t.DriverID
		}
		for _, h := range t.Helpers {
			v.Helpers[h.ID] = true
		}
	}
	v.T, v.PhuXe = t, tv.PhuXe
	all, err := delivery.Vehicles(ctx, s.DB, false)
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		if x.Active || t.VehicleID != nil && *t.VehicleID == x.ID {
			v.Vehicles = append(v.Vehicles, x)
		}
	}
	people, err := delivery.Couriers(ctx, s.DB, false)
	if err != nil {
		return nil, err
	}
	on := map[int64]bool{}
	if t.DriverID != nil {
		on[*t.DriverID] = true
	}
	for _, h := range t.Helpers {
		on[h.ID] = true
	}
	for _, x := range people {
		if x.Active || on[x.ID] {
			v.Couriers = append(v.Couriers, x)
		}
	}
	if v.Carriers, err = delivery.CarrierNames(ctx, s.DB); err != nil {
		return nil, err
	}
	v.Done = t.Step == "delivered"
	return v, nil
}

// tripDone trả lời sau một thao tác trên chuyến id: thành công thì bảng mới (htmx) hoặc về /deliveries; chuyến đã
// đổi bước thì 409 kèm bảng; thiếu người khi Xe đi thì 422 kèm khung Gán người; lỗi nhập thì 422 kèm câu báo.
func (s *Server) tripDone(w http.ResponseWriter, r *http.Request, id int64, err error) {
	var ie *delivery.InputError
	var fe *auth.ForbiddenError
	switch {
	case err == nil && !isHX(r):
		http.Redirect(w, r, "/deliveries", http.StatusSeeOther)
	case err == nil:
		s.renderBoard(w, r, http.StatusOK, "")
	case errors.Is(err, delivery.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.Is(err, delivery.ErrStepChanged):
		s.renderBoard(w, r, http.StatusConflict, "Chuyến vừa đổi ở máy khác; bảng đã cập nhật")
	case errors.Is(err, delivery.ErrNeedAssign):
		s.needPeople(w, r, id)
	case errors.As(err, &ie):
		if !isHX(r) {
			s.renderPageMsg(w, r, ie.Msg)
			return
		}
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "deliveries", "deliv_msg", "", ie.Msg)
	default:
		s.serverError(w, "giao hàng", err)
	}
}

func (s *Server) renderPageMsg(w http.ResponseWriter, r *http.Request, msg string) {
	d, err := s.boardData(r, msg)
	if err != nil {
		s.serverError(w, "đọc bảng Chờ giao", err)
		return
	}
	s.render(w, r, http.StatusUnprocessableEntity, "deliveries", "Chờ giao", d)
}

func tripForm(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := pathID(w, r, "trip")
	if !ok {
		return 0, false
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func (s *Server) tripStep(w http.ResponseWriter, r *http.Request) {
	id, ok := tripForm(w, r)
	if !ok {
		return
	}
	err := delivery.Step(r.Context(), s.DB, currentUser(r), s.Now(), id, r.PostForm.Get("from"), r.PostForm.Get("to"))
	s.tripDone(w, r, id, err)
}

// tripMove: POST /deliveries/{trip}/move, from, to (kéo thả, câu chuyện 8 tiêu chí 7, quyết định 33).
func (s *Server) tripMove(w http.ResponseWriter, r *http.Request) {
	id, ok := tripForm(w, r)
	if !ok {
		return
	}
	err := delivery.Move(r.Context(), s.DB, currentUser(r), s.Now(), id, r.PostForm.Get("from"), r.PostForm.Get("to"))
	s.tripDone(w, r, id, err)
}

// needPeople: Xe đi (hay kéo tới Đang giao) khi chưa đủ người: khung chi tiết 422, khối Người đi giao báo thiếu,
// con trỏ ở ô thiếu đầu tiên (tiêu chí 8.5).
func (s *Server) needPeople(w http.ResponseWriter, r *http.Request, id int64) {
	t, err := delivery.Get(r.Context(), s.DB, id)
	if err != nil {
		s.tripDone(w, r, id, err)
		return
	}
	form := &assignView{Method: t.Info.Method, Carrier: t.Carrier, Helpers: map[int64]bool{}, Error: delivery.MsgNeedPeople}
	if t.CarrierFee != nil {
		form.Fee = money.Format(*t.CarrierFee)
	}
	for _, h := range t.Helpers {
		form.Helpers[h.ID] = true
	}
	if t.VehicleID != nil {
		form.Vehicle = *t.VehicleID
	}
	if t.DriverID != nil {
		form.Driver = *t.DriverID
	}
	switch {
	case t.Info.Method == "outside":
		form.Focus = "carrier"
	case t.VehicleID == nil:
		form.Focus = "vehicle"
	default:
		form.Focus = "driver"
	}
	s.renderAssign(w, r, http.StatusUnprocessableEntity, id, "", form)
}

func (s *Server) tripUndo(w http.ResponseWriter, r *http.Request) {
	id, ok := tripForm(w, r)
	if !ok {
		return
	}
	s.tripDone(w, r, id, delivery.Undo(r.Context(), s.DB, currentUser(r), s.Now(), id, r.PostForm.Get("from")))
}

func optRef(v string) (*int64, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return &n, err
}

// tripAssign: POST /deliveries/{trip}/assign, method, vehicle, driver, helpers (nhiều), carrier, fee; then =
// on_road thì lưu xong bấm Xe đi luôn (mở từ nút Xe đi, tiêu chí 2.4).
func (s *Server) tripAssign(w http.ResponseWriter, r *http.Request) {
	id, ok := tripForm(w, r)
	if !ok {
		return
	}
	f := r.PostForm
	in := delivery.AssignInput{Method: f.Get("method"), Carrier: f.Get("carrier")}
	form := &assignView{Method: in.Method, Carrier: in.Carrier, Fee: f.Get("fee"), Helpers: map[int64]bool{}}
	err := func() error {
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
		return delivery.Assign(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
	}()
	if in.VehicleID != nil {
		form.Vehicle = *in.VehicleID
	}
	if in.DriverID != nil {
		form.Driver = *in.DriverID
	}
	then := f.Get("then")
	var ie *delivery.InputError
	if errors.Is(err, delivery.ErrNeedAssign) {
		ie = &delivery.InputError{Msg: delivery.MsgNeedPeople}
	}
	if ie != nil || errors.As(err, &ie) {
		form.Error = ie.Msg
		s.renderAssign(w, r, http.StatusUnprocessableEntity, id, then, form)
		return
	}
	if err == nil && f.Get("inline") == "1" { // khối Người đi giao của khung chi tiết: lưu ngay khi đổi
		s.renderAssign(w, r, http.StatusOK, id, "", &assignView{Saved: true})
		return
	}
	if err == nil && then == "on_road" {
		err = delivery.Step(r.Context(), s.DB, currentUser(r), s.Now(), id, "prepared", "on_road")
	}
	s.tripDone(w, r, id, err)
}

func (s *Server) tripCarrierFee(w http.ResponseWriter, r *http.Request) {
	id, ok := tripForm(w, r)
	if !ok {
		return
	}
	var fee *int64
	var err error
	if v := strings.TrimSpace(r.PostForm.Get("fee")); v != "" {
		if fee, err = parseMoney(v); err != nil {
			err = &delivery.InputError{Msg: "Xe thu: " + err.Error()}
		}
	}
	if err == nil {
		err = delivery.SetCarrierFee(r.Context(), s.DB, currentUser(r), s.Now(), id, fee)
	}
	s.tripDone(w, r, id, err)
}

func (s *Server) tripSigned(w http.ResponseWriter, r *http.Request) {
	id, ok := tripForm(w, r)
	if !ok {
		return
	}
	s.tripDone(w, r, id, delivery.MarkSigned(r.Context(), s.DB, currentUser(r), s.Now(), id))
}

// qtyText viết số lượng kiểu Việt Nam (10,3), như hàm qty của mẫu trang.
func qtyText(r *big.Rat) string { return funcs["qty"].(func(*big.Rat) string)(r) }

// leftQty là số còn phải giao của dòng l: số bán trừ số đã trả qua phiếu đổi trả.
func leftQty(l sales.Line) *big.Rat {
	left := new(big.Rat).Set(l.Qty)
	if l.ReturnedQty != nil {
		left.Sub(left, l.ReturnedQty)
	}
	return left
}
