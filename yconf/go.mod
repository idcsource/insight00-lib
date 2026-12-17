module github.com/idcsource/insight00-lib/yconf

go 1.24.0

require (
	github.com/goccy/go-yaml v1.17.1
	github.com/idcsource/insight00-lib/base v0.0.0-20250415065410-46f0bc389a6e
	github.com/idcsource/insight00-lib/jconf v0.0.0-20240428062806-d9ab722b2258
)

replace github.com/idcsource/insight00-lib/base => ../base

replace github.com/idcsource/insight00-lib/jconf => ../jconf
