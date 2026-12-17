package names

func bad(fl string) { // want `spell out "fl" instead of a cryptic shorthand`
	ss := fl // want `spell out "ss" instead of a cryptic shorthand`
	ms := 1  // want `spell out "ms" instead of a cryptic shorthand`
	bs := 2  // want `spell out "bs" instead of a cryptic shorthand`
	st := 3  // want `spell out "st" instead of a cryptic shorthand`
	tc := 4  // want `spell out "tc" instead of a cryptic shorthand`
	bn := 5  //lint:ignore crypticname bench binary shorthand
	_, _, _, _, _, _ = ss, ms, bs, st, tc, bn
}

type sample struct {
	st string
}

func good(vm, id string, ok bool) sample {
	value := vm + id
	if ok {
		return sample{st: value}
	}
	return sample{}
}
