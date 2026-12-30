package controller

import "testing"

func TestExtractPlatformURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"复制打开抖音 https://v.douyin.com/l8Gkbd2422w/ 0@: 看看这家店", "https://v.douyin.com/l8Gkbd2422w/"},
		{"https://v.douyin.com/abc/0@:", "https://v.douyin.com/abc/"},
		{"http://dpurl.cn/IOJgDKCz", "http://dpurl.cn/IOJgDKCz"},
		{"  https://www.meituan.com/shop/1。", "https://www.meituan.com/shop/1"},
		{"这家店不错，快来看看", ""},
		{"", ""},
		{"javascript:alert(1)", ""},
	}
	for _, tc := range cases {
		if got := extractPlatformURL(tc.in); got != tc.want {
			t.Errorf("extractPlatformURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
