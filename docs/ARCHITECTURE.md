# 架构图

[English](ARCHITECTURE.en.md) | [中文](ARCHITECTURE.md)

这里提供适合仓库阅读器的三种查看方式：

- 总览预览图：[docs/rendered/indie-architecture-overview.zh.preview.svg](rendered/indie-architecture-overview.zh.preview.svg)
- 可缩放 SVG 原图：[docs/indie-architecture-overview.zh.svg](indie-architecture-overview.zh.svg)
- 分段阅读图：见下方三个分段

## 总览预览

![indie 中文架构总览](rendered/indie-architecture-overview.zh.preview.svg)

说明：
- 图中内容按当前真实实现整理，不复制示例图中的业务内容
- 重点体现三种接入、统一治理、DB-backed runtime、active-active 集群与 Dashboard-first 模式
- 若 GitHub 预览里文字偏小，直接打开 SVG 原图即可无损放大

## 分段阅读

### 1. 接入与治理核心

![indie 架构图第 1 段](rendered/indie-architecture-overview.zh.section-1.svg)

### 2. 运行时、状态与路由

![indie 架构图第 2 段](rendered/indie-architecture-overview.zh.section-2.svg)

### 3. 部署形态与边界

![indie 架构图第 3 段](rendered/indie-architecture-overview.zh.section-3.svg)

## 阅读建议

- 快速了解整体结构：先看预览图
- 查看细节：直接打开 SVG 原图并放大
- 阅读 README 中的能力与使用路径：[README.md](../README.md)
