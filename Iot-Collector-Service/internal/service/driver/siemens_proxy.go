/*
* 日期: 2026-11-25
* 作者: 范范zwf
* 描述: Siemens_S7 驱动的远程代理（snap7 CGO 隔离方案·manager 适配层）。
* 实现与进程内驱动完全同构的 driverEntry 五件套（New/Connect/Close/UpdatePoints/Write），
* 内部全部转发给 workerSupervisor 管的子进程。manager 的按 id 加锁、ResetConfig 生命周期、
* 数据回调注入等语义保持不变——上层调用方（init.go/subscribe.go/write.go）零改动。
* 主服务二进制不再 import siemens 包，libsnap7.so 只存在于 siemens-worker 的链接依赖里。
 */

package driver

import (
	"collector/internal/driveripc"
	"collector/internal/model"
	"collector/internal/repo/mysql"
)

type siemensProxy struct {
	sup *workerSupervisor
}

func newSiemensProxy(driveId uint) *siemensProxy {
	return &siemensProxy{sup: newWorkerSupervisor(driveId)}
}

// New 保存配置快照 → 确保 worker 存活 → 转发行内 New（解析配置+组包，纯子进程内动作）
func (p *siemensProxy) New(Drive mysql.Drive_Config_Query_type, Points []mysql.Point_Config_Query_type) error {
	req := &driveripc.NewReq{Drive: Drive, Points: Points}
	p.sup.setConfig(req)
	p.sup.markDesired(true)
	if err := p.sup.ensureRunning(); err != nil {
		return err
	}
	return p.sup.call(driveripc.MsgCallNew, *req, workerNewTimeout)
}

// Connect 绑定数据回调 → 子进程内建立 PLC 连接并启动轮询。
// worker 内的 Siemens_S7.Connect 自带 generation 作废旧循环，重复调用幂等。
func (p *siemensProxy) Connect(callback func([]model.Value_type) error) error {
	p.sup.setCallback(callback)
	if err := p.sup.ensureRunning(); err != nil {
		return err
	}
	if err := p.sup.call(driveripc.MsgCallConnect, nil, workerConnectTimeout); err != nil {
		return err
	}
	p.sup.markAttached(true)
	return nil
}

// Close 收割 worker（区别于进程内 Close 仅断连接：进程没了自然没有连接）。
// 配置快照保留，后续 New/Connect 可直接重放拉起。
func (p *siemensProxy) Close() error {
	p.sup.markAttached(false)
	return p.sup.stop()
}

// UpdatePoints 热更新点位：worker 在跑就走 RPC；不在跑只更新快照（重放时自动带上新点位）
func (p *siemensProxy) UpdatePoints(Points []mysql.Point_Config_Query_type) error {
	p.sup.updateStoredPoints(Points)
	if !p.sup.isRunning() {
		return nil
	}
	return p.sup.call(driveripc.MsgCallUpdatePoints, driveripc.UpdatePointsReq{Points: Points}, workerCallTimeout)
}

// Write 写值转发；worker 不在运行（重拉窗口/熔断）时快速失败，由上层提示重试
func (p *siemensProxy) Write(values []model.Value_type) error {
	return p.sup.call(driveripc.MsgCallWrite, driveripc.WriteReq{Values: values}, workerWriteTimeout)
}
