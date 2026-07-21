package selfstat

import (
	"net/http"
	"strconv"
	"strings"
)

// PromHandler exposes the registry in Prometheus text exposition format. The
// shipped deployment needs nothing external and leaves this listener off; it
// exists so an operator who already runs Prometheus is not forced to choose
// between their stack and this one.
func PromHandler(reg *Registry) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

		var b strings.Builder
		for _, m := range reg.Snapshot() {
			b.WriteString("# TYPE ")
			b.WriteString(m.Name)
			b.WriteByte(' ')
			b.WriteString(promType(m.Name))
			b.WriteByte('\n')
			b.WriteString(m.Name)
			b.WriteByte(' ')
			b.WriteString(strconv.FormatFloat(m.Value, 'g', -1, 64))
			b.WriteByte('\n')
		}
		_, _ = w.Write([]byte(b.String()))
	})
}

// promType classifies a metric by its suffix: cumulative names end in _total,
// _count or _sum_ms; everything else is an instantaneous gauge.
func promType(name string) string {
	switch {
	case strings.HasSuffix(name, "_total"),
		strings.HasSuffix(name, "_count"),
		strings.HasSuffix(name, "_sum_ms"):
		return "counter"
	default:
		return "gauge"
	}
}
