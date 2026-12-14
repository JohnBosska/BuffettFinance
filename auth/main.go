package main

import (
	"cashcraft/internal/config"
	"cashcraft/rpc"
	"context"
	"database/sql"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log"
	"net"
	"regexp"
	"strconv"
	"time"
)

type server struct {
	rpc.UnimplementedAuthServer
	db     *sql.DB
	secret []byte
}

var username = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,64}$`)

func (s server) Register(ctx context.Context, c *rpc.Credentials) (*rpc.Token, error) {
	if !username.MatchString(c.Login) || len(c.Password) < 10 || len(c.Password) > 72 {
		return nil, status.Error(codes.InvalidArgument, "login must be 3-64 ASCII letters, digits or ._- and password 10-72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, status.Error(codes.Internal, "hash failure")
	}
	var id int64
	err = s.db.QueryRowContext(ctx, "INSERT INTO users(login,hash) VALUES($1,$2) RETURNING id", c.Login, string(hash)).Scan(&id)
	var pe *pq.Error
	if errors.As(err, &pe) && pe.Code == "23505" {
		return nil, status.Error(codes.AlreadyExists, "login taken")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "registration failed")
	}
	return s.issue(id)
}
func (s server) Login(ctx context.Context, c *rpc.Credentials) (*rpc.Token, error) {
	var id int64
	var hash string
	err := s.db.QueryRowContext(ctx, "SELECT id,hash FROM users WHERE login=$1", c.Login).Scan(&id, &hash)
	if err != nil && err != sql.ErrNoRows {
		return nil, status.Error(codes.Internal, "login failed")
	}
	if err != nil || len(c.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(c.Password)) != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid credentials")
	}
	return s.issue(id)
}
func (s server) issue(id int64) (*rpc.Token, error) {
	claims := jwt.RegisteredClaims{Subject: strconv.FormatInt(id, 10), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)), Issuer: "buffett"}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return nil, status.Error(codes.Internal, "sign failed")
	}
	return &rpc.Token{Token: token}, nil
}
func main() {
	db := config.Database()
	defer db.Close()
	lis, err := net.Listen("tcp", config.Required("AUTH_LISTEN"))
	if err != nil {
		log.Fatal(err)
	}
	g := grpc.NewServer()
	rpc.RegisterAuthServer(g, server{db: db, secret: config.Secret()})
	log.Fatal(g.Serve(lis))
}
