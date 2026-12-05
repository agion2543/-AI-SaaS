// Package observability provides lightweight, in-process runtime metrics
// and a read-only runtime status summary for the super-admin surface.
//
// It deliberately avoids a heavy monitoring stack: counters live in memory
// and reset on process restart, which the snapshot states explicitly via
// the process start time. Only Gin route templates are recorded, never raw
// URL paths, query strings, headers, bodies, or client identifiers.
package observability

import (
	"sort"
	"sync"
	"time"
)

// latencyBucketBoundsMs are the upper bounds (inclusive) of the latency
// histogram in milliseconds. The final bucket is everything above the last
// bound.
var latencyBucketBoundsMs = []float64{10, 50, 100, 250, 500, 1000, 2500, 5000}

const (
	// maxTrackedRoutes bounds memory: route templates beyond this collapse
	// into a single overflow entry.
	maxTrackedRoutes = 256
	overflowRoute    = "-other"
	unmatchedRoute   = "-"
	topRoutesLimit   = 20
)

type routeStats struct {
	count      int64
	serverErrs int64
	clientErrs int64
	slow       int64
	sumMs      float64
	maxMs      float64
}

// Collector aggregates request metrics in memory. It is safe for
// concurrent use.
type Collector struct {
	mu            sync.Mutex
	startedAt     time.Time
	slowThreshold time.Duration

	total      int64
	status2xx  int64
	status3xx  int64
	status4xx  int64
	status5xx  int64
	slow       int64
	sumMs      float64
	maxMs      float64
	buckets    []int64
	routes     map[string]*routeStats
	lastError  time.Time
	lastSlowAt time.Time
}

func NewCollector(slowThreshold time.Duration) *Collector {
	if slowThreshold <= 0 {
		slowThreshold = time.Second
	}
	return &Collector{
		startedAt:     time.Now(),
		slowThreshold: slowThreshold,
		buckets:       make([]int64, len(latencyBucketBoundsMs)+1),
		routes:        make(map[string]*routeStats),
	}
}

func (c *Collector) SlowThreshold() time.Duration {
	return c.slowThreshold
}

func (c *Collector) StartedAt() time.Time {
	return c.startedAt
}

// Record adds one completed request. route must be a route template
// (method + Gin FullPath); an empty route is recorded as unmatched.
func (c *Collector) Record(method, route string, status int, duration time.Duration) {
	if route == "" {
		route = unmatchedRoute
	}
	key := method + " " + route
	ms := float64(duration) / float64(time.Millisecond)
	now := time.Now()

	c.mu.Lock()
	defer c.mu.Unlock()

	c.total++
	switch {
	case status >= 500:
		c.status5xx++
		c.lastError = now
	case status >= 400:
		c.status4xx++
	case status >= 300:
		c.status3xx++
	default:
		c.status2xx++
	}
	isSlow := duration >= c.slowThreshold
	if isSlow {
		c.slow++
		c.lastSlowAt = now
	}
	c.sumMs += ms
	if ms > c.maxMs {
		c.maxMs = ms
	}
	bucket := len(latencyBucketBoundsMs)
	for i, bound := range latencyBucketBoundsMs {
		if ms <= bound {
			bucket = i
			break
		}
	}
	c.buckets[bucket]++

	rs, ok := c.routes[key]
	if !ok {
		if len(c.routes) >= maxTrackedRoutes {
			key = overflowRoute
			rs, ok = c.routes[key]
		}
		if !ok {
			rs = &routeStats{}
			c.routes[key] = rs
		}
	}
	rs.count++
	if status >= 500 {
		rs.serverErrs++
	} else if status >= 400 {
		rs.clientErrs++
	}
	if isSlow {
		rs.slow++
	}
	rs.sumMs += ms
	if ms > rs.maxMs {
		rs.maxMs = ms
	}
}

type LatencyBucket struct {
	UpperBoundMs float64 `json:"upper_bound_ms"` // 0 means above the previous bound
	Count        int64   `json:"count"`
}

type RouteSnapshot struct {
	Route        string  `json:"route"`
	Requests     int64   `json:"requests"`
	ServerErrors int64   `json:"server_errors"`
	ClientErrors int64   `json:"client_errors"`
	SlowRequests int64   `json:"slow_requests"`
	AverageMs    float64 `json:"average_ms"`
	MaxMs        float64 `json:"max_ms"`
}

type Snapshot struct {
	ProcessStartedAt time.Time `json:"process_started_at"`
	UptimeSeconds    int64     `json:"uptime_seconds"`
	SlowThresholdMs  int64     `json:"slow_threshold_ms"`
	TotalRequests    int64     `json:"total_requests"`
	Status2xx        int64     `json:"status_2xx"`
	Status3xx        int64     `json:"status_3xx"`
	Status4xx        int64     `json:"status_4xx"`
	Status5xx        int64     `json:"status_5xx"`
	// ErrorRate is 5xx / total since process start; ClientErrorRate is
	// 4xx / total. Both are 0 when no request has been recorded.
	ErrorRate         float64         `json:"error_rate"`
	ClientErrorRate   float64         `json:"client_error_rate"`
	SlowRequests      int64           `json:"slow_requests"`
	AverageMs         float64         `json:"average_ms"`
	MaxMs             float64         `json:"max_ms"`
	LatencyBuckets    []LatencyBucket `json:"latency_buckets"`
	LastServerErrorAt *time.Time      `json:"last_server_error_at,omitempty"`
	LastSlowRequestAt *time.Time      `json:"last_slow_request_at,omitempty"`
	TopRoutes         []RouteSnapshot `json:"top_routes"`
	TrackedRouteCount int             `json:"tracked_route_count"`
	Note              string          `json:"note"`
}

func (c *Collector) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	snap := Snapshot{
		ProcessStartedAt:  c.startedAt,
		UptimeSeconds:     int64(time.Since(c.startedAt).Seconds()),
		SlowThresholdMs:   c.slowThreshold.Milliseconds(),
		TotalRequests:     c.total,
		Status2xx:         c.status2xx,
		Status3xx:         c.status3xx,
		Status4xx:         c.status4xx,
		Status5xx:         c.status5xx,
		SlowRequests:      c.slow,
		MaxMs:             c.maxMs,
		TrackedRouteCount: len(c.routes),
		Note:              "内存聚合，进程重启后清零；错误率为5xx占比，4xx单独统计；仅记录路由模板，不含原始路径、查询串或客户端标识。",
	}
	if c.total > 0 {
		snap.ErrorRate = float64(c.status5xx) / float64(c.total)
		snap.ClientErrorRate = float64(c.status4xx) / float64(c.total)
		snap.AverageMs = c.sumMs / float64(c.total)
	}
	snap.LatencyBuckets = make([]LatencyBucket, len(c.buckets))
	for i, count := range c.buckets {
		bound := 0.0
		if i < len(latencyBucketBoundsMs) {
			bound = latencyBucketBoundsMs[i]
		}
		snap.LatencyBuckets[i] = LatencyBucket{UpperBoundMs: bound, Count: count}
	}
	if !c.lastError.IsZero() {
		t := c.lastError
		snap.LastServerErrorAt = &t
	}
	if !c.lastSlowAt.IsZero() {
		t := c.lastSlowAt
		snap.LastSlowRequestAt = &t
	}

	routes := make([]RouteSnapshot, 0, len(c.routes))
	for key, rs := range c.routes {
		avg := 0.0
		if rs.count > 0 {
			avg = rs.sumMs / float64(rs.count)
		}
		routes = append(routes, RouteSnapshot{
			Route:        key,
			Requests:     rs.count,
			ServerErrors: rs.serverErrs,
			ClientErrors: rs.clientErrs,
			SlowRequests: rs.slow,
			AverageMs:    avg,
			MaxMs:        rs.maxMs,
		})
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Requests != routes[j].Requests {
			return routes[i].Requests > routes[j].Requests
		}
		return routes[i].Route < routes[j].Route
	})
	if len(routes) > topRoutesLimit {
		routes = routes[:topRoutesLimit]
	}
	snap.TopRoutes = routes
	return snap
}
