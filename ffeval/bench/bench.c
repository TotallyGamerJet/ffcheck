#include <stddef.h>
#include <stdint.h>

int64_t bench_add(int64_t a, int64_t b) { return a + b; }

uint64_t bench_sum(const uint8_t *p, size_t n) {
	uint64_t s = 0;
	for (size_t i = 0; i < n; i++) s += p[i];
	return s;
}

struct bench_desc { const uint8_t *title; };

size_t bench_desc_first(const struct bench_desc *d) { return d->title[0]; }

typedef int64_t (*bench_cb)(int64_t);

int64_t bench_call(bench_cb cb, int64_t x) { return cb(x); }
