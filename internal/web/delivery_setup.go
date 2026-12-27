package web

import (
	"errors"
	"net/http"
	"strconv"

	"thuantien/internal/auth"
	"thuantien/internal/delivery"
)

// Bảng xe, người đi giao (specs/004-giao-hang câu chuyện 4, bản vẽ 9 tab C): một trang, mỗi dòng một form; chỉ
// người có quyền Quản lý nhân viên (PermManageStaff; 004 FR-209, 007 FR-503). Nhân viên thấy danh sách khi chọn ở khung Gán người.
func (s *Server) deliverySetupRoutes() {
	p := auth.PermManageStaff
	s.route("GET /settings/delivery", p, s.deliverySetupPage)
	s.route("POST /settings/vehicles", p, s.vehicleSave)
	s.route("POST /settings/vehicles/{id}", p, s.vehicleSave)
	s.route("POST /settings/vehicles/{id}/delete", p, s.vehicleDelete)
	s.route("POST /settings/couriers", p, s.courierSave)
	s.route("POST /settings/couriers/{id}", p, s.courierSave)
	s.route("POST /settings/couriers/{id}/delete", p, s.courierDelete)
}

type deliverySetupData struct {
	Vehicles []delivery.Vehicle
	Couriers []delivery.Courier
	// Lỗi của form vừa gửi: Kind "vehicle"/"courier", ID 0 là dòng thêm mới; Form giữ chữ đã gõ.
	ErrKind string
	ErrID   int64
	Err     string
	Form    map[string]string
}

func (s *Server) renderDeliverySetup(w http.ResponseWriter, r *http.Request, status int, d deliverySetupData) {
	var err error
	if d.Vehicles, err = delivery.Vehicles(r.Context(), s.DB, false); err != nil {
		s.serverError(w, "đọc xe", err)
		return
	}
	if d.Couriers, err = delivery.Couriers(r.Context(), s.DB, false); err != nil {
		s.serverError(w, "đọc người đi giao", err)
		return
	}
	s.render(w, r, status, "delivery_setup", "Xe, người đi giao", d)
}

func (s *Server) deliverySetupPage(w http.ResponseWriter, r *http.Request) {
	s.renderDeliverySetup(w, r, http.StatusOK, deliverySetupData{})
}

// idParam là {id} của địa chỉ, 0 nếu không có hoặc sai (dòng thêm mới).
func idParam(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// setupResult trả lời sau khi lưu, xóa: lỗi nhập thì vẽ lại trang (422) giữ chữ đã gõ.
func (s *Server) setupResult(w http.ResponseWriter, r *http.Request, kind string, id int64, err error, msg string) {
	var ie *delivery.InputError
	var fe *auth.ForbiddenError
	switch {
	case err == nil:
		s.saved(w, r, msg, "/settings/delivery")
	case errors.As(err, &ie):
		form := map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		s.renderDeliverySetup(w, r, http.StatusUnprocessableEntity, deliverySetupData{ErrKind: kind, ErrID: id, Err: ie.Msg, Form: form})
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.Is(err, delivery.ErrNotFound):
		http.NotFound(w, r)
	default:
		s.serverError(w, "lưu xe, người đi giao", err)
	}
}

func (s *Server) vehicleSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	in := delivery.VehicleInput{Plate: r.PostForm.Get("plate"), Name: r.PostForm.Get("name"), Active: r.PostForm.Get("active") != ""}
	id := idParam(r)
	var err error
	if r.PathValue("id") == "" {
		_, err = delivery.CreateVehicle(r.Context(), s.DB, currentUser(r), in)
	} else {
		_, err = delivery.UpdateVehicle(r.Context(), s.DB, currentUser(r), id, in)
	}
	s.setupResult(w, r, "vehicle", id, err, "Đã lưu xe")
}

func (s *Server) vehicleDelete(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	s.setupResult(w, r, "vehicle", idParam(r), delivery.DeleteVehicle(r.Context(), s.DB, currentUser(r), idParam(r)), "Đã xóa xe")
}

func (s *Server) courierSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	in := delivery.CourierInput{Name: r.PostForm.Get("name"), Phone: r.PostForm.Get("phone"), Active: r.PostForm.Get("active") != ""}
	id := idParam(r)
	var err error
	if r.PathValue("id") == "" {
		_, err = delivery.CreateCourier(r.Context(), s.DB, currentUser(r), in)
	} else {
		_, err = delivery.UpdateCourier(r.Context(), s.DB, currentUser(r), id, in)
	}
	s.setupResult(w, r, "courier", id, err, "Đã lưu người đi giao")
}

func (s *Server) courierDelete(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	s.setupResult(w, r, "courier", idParam(r), delivery.DeleteCourier(r.Context(), s.DB, currentUser(r), idParam(r)), "Đã xóa người đi giao")
}
