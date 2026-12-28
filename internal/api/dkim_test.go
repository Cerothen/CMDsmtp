package api

import "testing"

func TestRecordFits(t *testing.T) {
	for _, x := range []struct {
		list []string
		want string
	}{
		{nil, "missing"},
		{[]string{"v=DKIM1; k=rsa; p=AB+c/="}, "ok"},
		{[]string{"something else", "p=AB +c /=;t=s"}, "ok"},
		{[]string{"v=DKIM1; k=rsa; p=other"}, "different"},
		{[]string{"v=DKIM1; p="}, "different"},
	} {
		if got := recordFits(x.list, "AB+c/="); got != x.want {
			t.Errorf("%q: %s", x.list, got)
		}
	}
}
