module github.com/idcsource/insight00-lib/nst

go 1.24.0

require (
	github.com/idcsource/insight00-lib/base v0.0.0-20240515083921-ffdf2ffd8736
	github.com/idcsource/insight00-lib/iendecode v0.0.0-20240428062806-d9ab722b2258
	github.com/idcsource/insight00-lib/logs v0.0.0-20240515083921-ffdf2ffd8736
)

replace github.com/idcsource/insight00-lib/base => ../base

replace github.com/idcsource/insight00-lib/iendecode => ../iendecode

replace github.com/idcsource/insight00-lib/logs => ../logs
