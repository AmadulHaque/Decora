package loans

import (
	"context"
	"database/sql"
)

type Loan struct {
	ID         string `json:"id"`
	PersonName string `json:"personName"`
	Direction  string `json:"direction"`
	Principal  int64  `json:"principal"`
	Paid       int64  `json:"paid"`
	Remaining  int64  `json:"remaining"`
	Status     string `json:"status"`
	Date       string `json:"date"`
	DueDate    string `json:"dueDate,omitempty"`
	Note       string `json:"note,omitempty"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) List(ctx context.Context) ([]Loan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT l.id, COALESCE(p.name,''), l.direction, l.principal,
		l.date, COALESCE(l.due_date,''), COALESCE(l.note,''), l.status,
		COALESCE((SELECT SUM(lp.amount) FROM loan_payments lp
			WHERE lp.loan_id = l.id AND lp.deleted_at IS NULL), 0)
		FROM loans l LEFT JOIN people p ON p.id = l.person_id
		WHERE l.deleted_at IS NULL AND l.written_off_at IS NULL
		ORDER BY l.date DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Loan{}
	for rows.Next() {
		var l Loan
		if err := rows.Scan(&l.ID, &l.PersonName, &l.Direction, &l.Principal,
			&l.Date, &l.DueDate, &l.Note, &l.Status, &l.Paid); err != nil {
			return nil, err
		}
		l.Remaining = l.Principal - l.Paid
		if l.Remaining < 0 {
			l.Remaining = 0
		}
		if l.Paid > 0 && l.Remaining == 0 {
			l.Status = "repaid"
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
