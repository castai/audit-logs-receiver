package storage

import (
	"github.com/samber/lo"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"testing"
	"time"
)

func TestInMemoryStorage(t *testing.T) {
	logger := zap.L()

	t.Run("when new poll data is created by a constructor then Get provides correct data", func(t *testing.T) {
		r := require.New(t)

		backFromNow := 99
		s := NewInMemoryStorage(logger, backFromNow)

		p := s.Get()
		r.True(p.CheckPoint.Before(time.Now()))
		r.True(p.CheckPoint.After(time.Now().Add(-time.Second*time.Duration(backFromNow) - 100*time.Millisecond)))
	})

	t.Run("when new poll data is set by calling Save method then Get provides correct data", func(t *testing.T) {
		r := require.New(t)

		s := NewInMemoryStorage(logger, 1)
		p := PollData{
			CheckPoint:     time.Now(),
			NextCheckPoint: lo.ToPtr(time.Now().Add(2 * time.Second)),
			ToDate:         lo.ToPtr(time.Now().Add(1 * time.Second)),
		}
		err := s.Save(p)
		r.NoError(err)
		r.WithinDuration(p.CheckPoint, s.Get().CheckPoint, 0)
		r.WithinDuration(*p.ToDate, *s.Get().ToDate, 0)
		r.WithinDuration(*p.NextCheckPoint, *s.Get().NextCheckPoint, 0)
	})

	t.Run("when new poll data is set by calling Save method then Get provides correct data", func(t *testing.T) {
		r := require.New(t)

		p := PollData{
			CheckPoint:     time.Now(),
			NextCheckPoint: lo.ToPtr(time.Now().Add(2 * time.Second)),
			ToDate:         lo.ToPtr(time.Now().Add(1 * time.Second)),
		}
		s := persistentStorage{
			inMemoryStorage: inMemoryStorage{
				logger:   nil,
				pollData: p,
			},
		}

		err := s.validate()
		r.NoError(err)
		r.WithinDuration(p.CheckPoint, s.Get().CheckPoint, 0)
		r.WithinDuration(*p.ToDate, *s.Get().ToDate, 0)
		r.WithinDuration(*p.NextCheckPoint, *s.Get().NextCheckPoint, 0)
	})
}

func TestPersistentStorageValidate(t *testing.T) {
	type fields struct {
		filename        string
		inMemoryStorage inMemoryStorage
	}
	tests := []struct {
		name    string
		fields  fields
		wantErr bool
	}{
		{
			name: "correct data without next_check_point and to_date",
			fields: fields{
				inMemoryStorage: inMemoryStorage{
					pollData: PollData{
						CheckPoint: time.Now(),
					},
				},
			},
			wantErr: false,
		},
		{
			name: "correct data with next_check_point and to_date",
			fields: fields{
				inMemoryStorage: inMemoryStorage{
					pollData: PollData{
						CheckPoint:     time.Now(),
						NextCheckPoint: lo.ToPtr(time.Now().Add(2 * time.Second)),
						ToDate:         lo.ToPtr(time.Now().Add(1 * time.Second)),
					},
				},
			},
			wantErr: false,
		},
		{
			name: "incorrect data: to_date is missing when next_check_point is provided",
			fields: fields{
				inMemoryStorage: inMemoryStorage{
					pollData: PollData{
						CheckPoint:     time.Now(),
						NextCheckPoint: lo.ToPtr(time.Now().Add(1 * time.Second)),
					},
				},
			},
			wantErr: true,
		},
		{
			name: "incorrect data: check_point is beyond next_check_point",
			fields: fields{
				inMemoryStorage: inMemoryStorage{
					pollData: PollData{
						CheckPoint:     time.Now().Add(3 * time.Second),
						NextCheckPoint: lo.ToPtr(time.Now().Add(2 * time.Second)),
						ToDate:         lo.ToPtr(time.Now().Add(1 * time.Second)),
					},
				},
			},
			wantErr: true,
		},
		{
			name: "incorrect data: check_point is beyond to_date",
			fields: fields{
				inMemoryStorage: inMemoryStorage{
					pollData: PollData{
						CheckPoint:     time.Now().Add(2 * time.Second),
						NextCheckPoint: lo.ToPtr(time.Now().Add(3 * time.Second)),
						ToDate:         lo.ToPtr(time.Now().Add(1 * time.Second)),
					},
				},
			},
			wantErr: true,
		},
		{
			name: "incorrect data: to_date is beyond next_check_point",
			fields: fields{
				inMemoryStorage: inMemoryStorage{
					pollData: PollData{
						CheckPoint:     time.Now(),
						NextCheckPoint: lo.ToPtr(time.Now().Add(1 * time.Second)),
						ToDate:         lo.ToPtr(time.Now().Add(2 * time.Second)),
					},
				},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &persistentStorage{
				filename:        tt.fields.filename,
				inMemoryStorage: tt.fields.inMemoryStorage,
			}
			if err := s.validate(); (err != nil) != tt.wantErr {
				t.Errorf("validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPersistentStorageRepair(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name     string
		pollData PollData
		want     *time.Time
	}{
		{
			name: "to_date before check_point is clamped to check_point",
			pollData: PollData{
				CheckPoint:     now,
				NextCheckPoint: lo.ToPtr(now.Add(2 * time.Second)),
				ToDate:         lo.ToPtr(now.Add(-1 * time.Second)),
			},
			want: &now,
		},
		{
			name: "to_date after check_point is left as is",
			pollData: PollData{
				CheckPoint:     now,
				NextCheckPoint: lo.ToPtr(now.Add(2 * time.Second)),
				ToDate:         lo.ToPtr(now.Add(1 * time.Second)),
			},
			want: lo.ToPtr(now.Add(1 * time.Second)),
		},
		{
			name: "missing to_date is left as is",
			pollData: PollData{
				CheckPoint:     now,
				NextCheckPoint: nil,
				ToDate:         nil,
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &persistentStorage{
				inMemoryStorage: inMemoryStorage{
					logger:   zap.L(),
					pollData: tt.pollData,
				},
			}
			s.repair()
			if tt.want == nil {
				if s.Get().ToDate != nil {
					t.Errorf("repair() to_date = %v, want nil", s.Get().ToDate)
				}
				return
			}
			if !s.Get().ToDate.Equal(*tt.want) {
				t.Errorf("repair() to_date = %v, want %v", s.Get().ToDate, tt.want)
			}
		})
	}
}
