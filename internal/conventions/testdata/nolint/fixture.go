package fixture

var a = 1 //nolint

var b = 2 //nolint:all // silences everything

var c = 3 //nolint:depguard // silences a boundary linter

var d = 4 //nolint:gosec,forbidigo // hides a boundary linter in a list

var e = 5 // nolint:gomodguard_v2 // spaced form

var f = 6 //nolint:gosec // allowed
