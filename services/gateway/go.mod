module potok/gateway

go 1.27.3

require (
	github.com/golang-jwt/jwt/v5 v5.3.1
	golang.org/x/time v0.16.0
	potok/pkg v0.0.0
)

replace potok/pkg => ../pkg
