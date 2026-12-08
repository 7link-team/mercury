package support

import (
	"encoding/json"
	"fmt"
	"time"
	_ "time/tzdata"
)

type BusinessHours struct {
	Mode       string         `json:"mode" enum:"always,business"`
	TimeZone   string         `json:"time_zone,omitempty" maxLength:"64"`
	Days       []BusinessDay  `json:"days,omitempty" maxItems:"7"`
	Exceptions []BusinessDate `json:"exceptions,omitempty" maxItems:"100"`
}

type BusinessDay struct {
	Weekday     time.Weekday `json:"weekday" minimum:"0" maximum:"6"`
	StartMinute int          `json:"start_minute" minimum:"0" maximum:"1439"`
	EndMinute   int          `json:"end_minute" minimum:"1" maximum:"1440"`
}

type BusinessDate struct {
	Date        string `json:"date" minLength:"10" maxLength:"10"`
	Closed      bool   `json:"closed"`
	StartMinute int    `json:"start_minute,omitempty" minimum:"0" maximum:"1439"`
	EndMinute   int    `json:"end_minute,omitempty" minimum:"0" maximum:"1440"`
}

func (hours *BusinessHours) validate() error {
	if hours.Mode == "always" && hours.TimeZone == "" && len(hours.Days) == 0 && len(hours.Exceptions) == 0 {
		return nil
	}
	if hours.Mode != "business" || len(hours.Days) == 0 || len(hours.Days) > 7 || len(hours.Exceptions) > 100 || hours.TimeZone == "" || hours.TimeZone == "Local" {
		return ErrInvalid
	}
	if _, err := time.LoadLocation(hours.TimeZone); err != nil {
		return ErrInvalid
	}
	var seen [7]bool
	for _, day := range hours.Days {
		if day.Weekday < time.Sunday || day.Weekday > time.Saturday || seen[day.Weekday] ||
			day.StartMinute < 0 || day.EndMinute > 1440 || day.EndMinute <= day.StartMinute {
			return ErrInvalid
		}
		seen[day.Weekday] = true
	}
	dates := make(map[string]bool, len(hours.Exceptions))
	for _, exception := range hours.Exceptions {
		date, err := time.Parse(time.DateOnly, exception.Date)
		if err != nil || date.Year() < 1 || dates[exception.Date] {
			return ErrInvalid
		}
		if exception.Closed {
			if exception.StartMinute != 0 || exception.EndMinute != 0 {
				return ErrInvalid
			}
		} else if exception.StartMinute < 0 || exception.EndMinute > 1440 || exception.EndMinute <= exception.StartMinute {
			return ErrInvalid
		}
		dates[exception.Date] = true
	}
	return nil
}

func encodeBusinessHours(hours *BusinessHours) ([]byte, error) {
	if hours == nil {
		return nil, nil
	}
	if err := hours.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(hours)
}

func decodeBusinessHours(data []byte) (*BusinessHours, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var hours BusinessHours
	if err := json.Unmarshal(data, &hours); err != nil {
		return nil, fmt.Errorf("decode SLA business hours: %w", err)
	}
	if err := hours.validate(); err != nil {
		return nil, fmt.Errorf("invalid stored SLA business hours: %w", err)
	}
	return &hours, nil
}

func (hours *BusinessHours) deadline(now time.Time, minutes int) (*time.Time, error) {
	if minutes == 0 {
		return nil, nil
	}
	remaining := time.Duration(minutes) * time.Minute
	if hours == nil || hours.Mode == "always" {
		due := now.UTC().Add(remaining)
		return &due, nil
	}
	location, err := time.LoadLocation(hours.TimeZone)
	if err != nil {
		return nil, err
	}
	var weekdays [7]BusinessDay
	for _, day := range hours.Days {
		weekdays[day.Weekday] = day
	}
	exceptions := make(map[string]BusinessDate, len(hours.Exceptions))
	for _, exception := range hours.Exceptions {
		exceptions[exception.Date] = exception
	}
	local := now.In(location)
	date := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	for ; remaining > 0; date = date.AddDate(0, 0, 1) {
		day := weekdays[date.Weekday()]
		if exception, exists := exceptions[date.Format(time.DateOnly)]; exists {
			day.StartMinute = exception.StartMinute
			day.EndMinute = exception.EndMinute
		}
		if day.StartMinute == day.EndMinute {
			continue
		}
		start := date.Add(time.Duration(day.StartMinute) * time.Minute)
		end := date.Add(time.Duration(day.EndMinute) * time.Minute)
		// Intersect the local opening interval with each UTC offset period. A
		// missing local hour contributes zero time and a repeated hour contributes twice.
		limit := end.Add(24 * time.Hour)
		for cursor := laterTime(start.Add(-24*time.Hour), now.UTC()); cursor.Before(limit); {
			zoned := cursor.In(location)
			_, offset := zoned.Zone()
			_, transition := zoned.ZoneBounds()
			if transition.IsZero() || transition.After(limit) {
				transition = limit
			}
			shift := time.Duration(offset) * time.Second
			from := laterTime(cursor, start.Add(-shift))
			until := earlierTime(transition, end.Add(-shift))
			if until.After(from) {
				elapsed := until.Sub(from)
				if remaining <= elapsed {
					due := from.Add(remaining).UTC()
					return &due, nil
				}
				remaining -= elapsed
			}
			cursor = transition
		}
	}
	return nil, fmt.Errorf("could not calculate SLA deadline")
}

func laterTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlierTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
