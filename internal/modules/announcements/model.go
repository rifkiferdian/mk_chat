package announcements

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalid = errors.New("Data tidak valid. Periksa judul, isi, dan outlet tujuan")
var ErrForbidden = errors.New("Anda tidak berwenang mengelola pengumuman outlet ini")
var ErrNotFound = errors.New("Data tidak ditemukan atau tidak dapat diakses")
var ErrInUse = errors.New("Outlet masih memiliki anggota atau pengumuman. Nonaktifkan outlet untuk menjaga riwayatnya")
var ErrInactive = errors.New("Outlet atau pengguna tidak aktif")

type Authorizer interface {
	HasPermission(context.Context, uint64, string) (bool, error)
}
type Policy struct {
	UserID        uint64 `json:"-"`
	Global        bool   `json:"global"`
	Create        bool   `json:"create"`
	Publish       bool   `json:"publish"`
	ManageOutlets bool   `json:"manage_outlets"`
}
type Outlet struct {
	ID      uint64 `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Active  bool   `json:"is_active"`
	HRD     bool   `json:"is_hrd"`
	Count   int    `json:"member_count"`
}
type Member struct {
	ID           uint64 `json:"id"`
	Name         string `json:"name"`
	EmployeeCode string `json:"employee_code"`
	HRD          bool   `json:"is_hrd"`
	Active       bool   `json:"is_active"`
	Role         string `json:"role"`
}
type Announcement struct {
	ID          uint64     `json:"id"`
	Title       string     `json:"title"`
	Content     string     `json:"content"`
	OutletID    *uint64    `json:"outlet_id"`
	OutletName  string     `json:"outlet_name"`
	Author      string     `json:"author_name"`
	CreatedBy   uint64     `json:"created_by"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CanManage   bool       `json:"can_manage"`
}
type SaveRequest struct {
	Title    string  `json:"title"`
	Content  string  `json:"content"`
	OutletID *uint64 `json:"outlet_id"`
	Publish  bool    `json:"publish"`
}
type OutletRequest struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Active  bool   `json:"is_active"`
}
type Page struct {
	Items  []Announcement `json:"items"`
	More   bool           `json:"has_more"`
	Before uint64         `json:"next_cursor"`
}

func validate(req *SaveRequest) error {
	req.Title = strings.TrimSpace(req.Title)
	req.Content = strings.TrimSpace(req.Content)
	if !utf8.ValidString(req.Title) || !utf8.ValidString(req.Content) || utf8.RuneCountInString(req.Title) < 3 || utf8.RuneCountInString(req.Title) > 200 || utf8.RuneCountInString(req.Content) < 1 || utf8.RuneCountInString(req.Content) > 10000 || (req.OutletID != nil && *req.OutletID == 0) {
		return ErrInvalid
	}
	return nil
}
func validateOutlet(req *OutletRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Address = strings.TrimSpace(req.Address)
	if !utf8.ValidString(req.Name) || !utf8.ValidString(req.Address) || utf8.RuneCountInString(req.Name) < 2 || utf8.RuneCountInString(req.Name) > 120 || utf8.RuneCountInString(req.Address) > 500 {
		return ErrInvalid
	}
	return nil
}
