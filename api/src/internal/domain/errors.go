package domain

import "errors"

var (
	ErrWalletNotFound      = errors.New("wallet not found")
	ErrWalletAlreadyExists = errors.New("wallet already exists")
	ErrSelfTransfer        = errors.New("cannot transfer to own wallet") // 自分の財布には送れない
)
