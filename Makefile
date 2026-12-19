# 云杉 AI 客服 · 一键开发脚本
# 用法：
#   make            一键启动前后端（默认目标，等同 make dev）
#   make dev        启动后端 :8080 + 前端 :5173，Ctrl+C 一并退出
#   make backend    仅启动后端
#   make frontend   仅启动前端
#   make install    安装前后端依赖
#   make build      构建前端产物 + 后端二进制
#   make test       运行后端测试
#   make clean      清理构建产物

SHELL := /bin/sh

# WSL 会把 Windows 路径映射成 /mnt/<盘符>，但继承来的 PATH 里可能仍是
# /cygdrive/<盘符>（Cygwin 风格），导致找不到 npm。这里在 WSL 下统一转换。
IS_WSL := $(shell uname -s 2>/dev/null | grep -qi '^Linux' && grep -qi 'microsoft' /proc/version 2>/dev/null && echo 1)
ifeq ($(IS_WSL),1)
export PATH := $(shell printf '%s' '$(PATH)' | tr ':' '\n' | sed -E 's#^/cygdrive/([A-Za-z])#/mnt/\L\1#' | paste -sd: -)
endif

BACKEND_DIR  := backend
FRONTEND_DIR := frontend
BACKEND_BIN  := $(BACKEND_DIR)/bin/server
BACKEND_ADDR ?= :8080

.DEFAULT_GOAL := dev

.PHONY: help dev backend frontend install build build-backend build-frontend test clean

help:
	@echo "可用命令："
	@echo "  make / make dev   一键启动后端 ($(BACKEND_ADDR)) 与前端 (:5173)"
	@echo "  make backend      仅启动后端"
	@echo "  make frontend     仅启动前端"
	@echo "  make install      安装前后端依赖"
	@echo "  make build        构建前端产物与后端二进制"
	@echo "  make test         运行后端测试"
	@echo "  make clean        清理构建产物"

## 一键启动：并行拉起前后端，任一被中断时一并停止
dev:
	@echo ">>> 启动后端 $(BACKEND_ADDR) 与前端 http://localhost:5173 （Ctrl+C 停止）"
	@( trap 'kill $$BACK_PID $$FRONT_PID 2>/dev/null; wait 2>/dev/null' INT TERM; \
		$(MAKE) --no-print-directory backend & BACK_PID=$$!; \
		$(MAKE) --no-print-directory frontend & FRONT_PID=$$!; \
		wait )

## 仅启动后端（Go 会自动拉取依赖）
backend:
	cd $(BACKEND_DIR) && SERVER_ADDR=$(BACKEND_ADDR) go run ./cmd/server

## 仅启动前端（缺少 node_modules 时自动安装）
frontend:
	@if [ ! -d $(FRONTEND_DIR)/node_modules ]; then \
		echo ">>> 首次启动，安装前端依赖..."; \
		cd $(FRONTEND_DIR) && npm install; \
	fi
	cd $(FRONTEND_DIR) && npm run dev

## 安装依赖
install:
	cd $(BACKEND_DIR) && go mod download
	cd $(FRONTEND_DIR) && npm install

## 全量构建（前端静态产物由后端托管）
build: build-frontend build-backend

build-frontend:
	cd $(FRONTEND_DIR) && npm run build

build-backend:
	cd $(BACKEND_DIR) && go build -o bin/server ./cmd/server

## 后端测试
test:
	cd $(BACKEND_DIR) && go test ./...

## 清理构建产物（保留 data 目录与依赖）
clean:
	rm -rf $(BACKEND_DIR)/bin $(FRONTEND_DIR)/dist
