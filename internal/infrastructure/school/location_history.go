package school

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type recordedLocation struct {
	at                           time.Time
	latitude, longitude, address string
}

// latestRecordedLocation first checks recent records, then searches older history if needed.
func (c *Client) latestRecordedLocation(ctx context.Context, token, ruleID string) (recordedLocation, error) {
	now := c.now().In(time.FixedZone("北京时间", 8*3600))
	recentStart := now.AddDate(0, 0, -30)
	location, found, err := c.recordedLocationInRange(ctx, token, ruleID, recentStart, now, now)
	if err != nil || found {
		return location, err
	}
	// The records API accepts a date range. A second request covers all older records.
	oldest := time.Date(1970, 1, 1, 0, 0, 0, 0, now.Location())
	location, found, err = c.recordedLocationInRange(ctx, token, ruleID, oldest, recentStart.AddDate(0, 0, -1), now)
	if err != nil {
		return recordedLocation{}, fmt.Errorf("读取更早的签到记录失败: %w", err)
	}
	if !found {
		return recordedLocation{}, errors.New("该规则的历史签到记录中没有有效位置")
	}
	return location, nil
}

func (c *Client) recordedLocationInRange(ctx context.Context, token, ruleID string, start, end, now time.Time) (recordedLocation, bool, error) {
	query := url.Values{
		"ruleId": {ruleID}, "startDate": {start.Format(time.DateOnly)}, "endDate": {end.Format(time.DateOnly)},
	}
	result, err := c.request(ctx, token, "/api/checkin/records", query, nil)
	if err != nil {
		return recordedLocation{}, false, err
	}
	if !result.ok(false) {
		return recordedLocation{}, false, fmt.Errorf("无法读取该规则的签到记录: %s", result.message())
	}
	var records []record
	if json.Unmarshal(result.Data, &records) != nil {
		return recordedLocation{}, false, errors.New("无法读取该规则的签到记录")
	}
	var latest recordedLocation
	found := false
	startDay, endDay := start.Format(time.DateOnly), end.Format(time.DateOnly)
	for _, item := range records {
		if id := stringify(item.RuleID); id != "" && id != ruleID {
			continue
		}
		day, err := time.ParseInLocation(time.DateOnly, item.Date, now.Location())
		if err != nil || item.Date < startDay || item.Date > endDay {
			continue
		}
		at := recordTime(day, item.Time)
		if at.After(now) {
			continue
		}
		latitude, latErr := strconv.ParseFloat(stringify(item.Latitude), 64)
		longitude, lonErr := strconv.ParseFloat(stringify(item.Longitude), 64)
		if latErr != nil || lonErr != nil || math.IsNaN(latitude) || math.IsNaN(longitude) ||
			latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
			continue
		}
		if !found || at.After(latest.at) {
			lat := strconv.FormatFloat(latitude, 'f', -1, 64)
			lon := strconv.FormatFloat(longitude, 'f', -1, 64)
			address := strings.TrimSpace(item.Address)
			if address == "" {
				address = lat + ", " + lon
			}
			latest = recordedLocation{at: at, latitude: lat, longitude: lon, address: address}
			found = true
		}
	}
	return latest, found, nil
}

func recordTime(day time.Time, value string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999", "15:04:05.999999999", "15:04"} {
		parsed, err := time.ParseInLocation(layout, strings.TrimSpace(value), day.Location())
		if err == nil {
			local := parsed.In(day.Location())
			return time.Date(day.Year(), day.Month(), day.Day(), local.Hour(), local.Minute(), local.Second(), local.Nanosecond(), day.Location())
		}
	}
	return day
}
