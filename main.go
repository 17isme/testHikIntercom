package main

/*
#cgo CFLAGS: -I${SRCDIR}/sdk/include -D_WIN32_WINNT=0x0600
#cgo LDFLAGS: -L${SRCDIR}/sdk/lib -l:libHCNetSDK.a
#include <stdlib.h>
#include <string.h>
#include "HCNetSDK.h"

#ifndef COMM_ALARM_RING
#define COMM_ALARM_RING COMM_ALARM_VIDEO_INTERCOM
#endif

extern BOOL handleAlarmEventGo(LONG lCommand, NET_DVR_ALARMER* pAlarmer, char* pAlarmInfo, DWORD dwBufLen, void* pUser);

BOOL CALLBACK goAlarmCallbackBridge(LONG lCommand, NET_DVR_ALARMER* pAlarmer, char* pAlarmInfo, DWORD dwBufLen, void* pUser) {
    return handleAlarmEventGo(lCommand, pAlarmer, pAlarmInfo, dwBufLen, pUser);
}
*/
import "C"

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"time"
	"unsafe"
)

type deviceConfig struct {
	address  string
	port     uint16
	username string
	password string
}

func (c deviceConfig) validate() error {
	if c.address == "" {
		return errors.New("必须指定设备 IP（-ip）")
	}
	if c.password == "" {
		return errors.New("必须指定密码（-pass）")
	}
	if c.port == 0 {
		return errors.New("端口不能为 0")
	}
	if c.username == "" {
		return errors.New("用户名不能为空")
	}
	return nil
}

var (
	deviceIP   = flag.String("ip", "", "设备 IP")
	devicePort = flag.Uint("port", 8000, "设备端口")
	deviceUser = flag.String("user", "admin", "登录用户名")
	devicePass = flag.String("pass", "", "登录密码")
)

func main() {
	flag.Parse()
	cfg := deviceConfig{
		address:  *deviceIP,
		port:     uint16(*devicePort),
		username: *deviceUser,
		password: *devicePass,
	}

	if err := cfg.validate(); err != nil {
		log.Fatalf("参数错误：%v", err)
	}

	if err := initSDK(); err != nil {
		log.Fatalf("初始化 SDK 失败：%v", err)
	}
	defer C.NET_DVR_Cleanup()

	userID, err := login(cfg)
	if err != nil {
		log.Fatalf("登录设备失败：%v", err)
	}
	defer C.NET_DVR_Logout(userID)

	if err := registerAlarmCallback(); err != nil {
		log.Fatalf("注册报警回调失败：%v", err)
	}

	alarmHandle, err := setupAlarm(userID)
	if err != nil {
		log.Fatalf("布防失败：%v", err)
	}
	defer C.NET_DVR_CloseAlarmChan_V30(alarmHandle)

	log.Printf("已连接 %s，开始监听可视对讲响铃事件（COMM_ALARM_RING），按 Ctrl+C 退出", cfg.address)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	<-ctx.Done()

	log.Println("收到退出信号，正在清理...")
}

func initSDK() error {
	if C.NET_DVR_Init() == 0 {
		return lastError("NET_DVR_Init")
	}

	C.NET_DVR_SetConnectTime(2000, 3)
	C.NET_DVR_SetReconnect(10000, C.TRUE)

	logDir := filepath.Join(".", "logs")
	if err := os.MkdirAll(logDir, 0o755); err == nil {
		cPath := C.CString(logDir + "\\")
		defer C.free(unsafe.Pointer(cPath))
		C.NET_DVR_SetLogToFile(2, cPath, C.TRUE)
	}

	return nil
}

func login(cfg deviceConfig) (C.LONG, error) {
	var loginInfo C.NET_DVR_USER_LOGIN_INFO
	loginInfo.dwSize = C.DWORD(unsafe.Sizeof(loginInfo))
	writeCString(unsafe.Pointer(&loginInfo.sDeviceAddress[0]), C.NET_DVR_DEV_ADDRESS_MAX_LEN, cfg.address)
	writeCString(unsafe.Pointer(&loginInfo.sUserName[0]), C.NET_DVR_LOGIN_USERNAME_MAX_LEN, cfg.username)
	writeCString(unsafe.Pointer(&loginInfo.sPassword[0]), C.NET_DVR_LOGIN_PASSWD_MAX_LEN, cfg.password)
	loginInfo.wPort = C.WORD(cfg.port)
	loginInfo.bUseAsynLogin = 0

	var deviceInfo C.NET_DVR_DEVICEINFO_V40
	userID := C.NET_DVR_Login_V40(&loginInfo, &deviceInfo)
	if userID < 0 {
		return -1, lastError("NET_DVR_Login_V40")
	}
	return userID, nil
}

func registerAlarmCallback() error {
	if C.NET_DVR_SetDVRMessageCallBack_V31((C.MSGCallBack_V31)(unsafe.Pointer(C.goAlarmCallbackBridge)), nil) == 0 {
		return lastError("NET_DVR_SetDVRMessageCallBack_V31")
	}
	return nil
}

func setupAlarm(userID C.LONG) (C.LONG, error) {
	var alarmParam C.NET_DVR_SETUPALARM_PARAM
	alarmParam.dwSize = C.DWORD(unsafe.Sizeof(alarmParam))
	alarmParam.byLevel = 0
	alarmParam.byAlarmInfoType = 1
	alarmParam.byRetAlarmTypeV40 = 1
	alarmParam.byRetDevInfoVersion = 1
	alarmParam.byDeployType = 1

	handle := C.NET_DVR_SetupAlarmChan_V41(userID, &alarmParam)
	if handle < 0 {
		return -1, lastError("NET_DVR_SetupAlarmChan_V41")
	}
	return handle, nil
}

func lastError(op string) error {
	code := uint32(C.NET_DVR_GetLastError())
	return fmt.Errorf("%s 调用失败，错误码=%d", op, code)
}

func writeCString(buf unsafe.Pointer, bufLen C.int, value string) {
	if buf == nil || bufLen <= 0 {
		return
	}
	target := unsafe.Slice((*byte)(buf), int(bufLen))
	for i := range target {
		target[i] = 0
	}
	copy(target, []byte(value))
}

func readCString(buf unsafe.Pointer, bufLen int) string {
	if buf == nil || bufLen <= 0 {
		return ""
	}
	raw := unsafe.Slice((*byte)(buf), bufLen)
	n := bytes.IndexByte(raw, 0)
	if n < 0 {
		n = len(raw)
	}
	return string(raw[:n])
}

func convertTime(t C.NET_DVR_TIME_EX) time.Time {
	if t.wYear == 0 {
		return time.Now()
	}
	return time.Date(
		int(t.wYear),
		time.Month(t.byMonth),
		int(t.byDay),
		int(t.byHour),
		int(t.byMinute),
		int(t.bySecond),
		0,
		time.Local,
	)
}

func alarmerIP(pAlarmer *C.NET_DVR_ALARMER) string {
	if pAlarmer == nil || pAlarmer.byDeviceIPValid == 0 {
		return ""
	}
	return readCString(unsafe.Pointer(&pAlarmer.sDeviceIP[0]), 128)
}

func deviceNumber(alarm *C.NET_DVR_VIDEO_INTERCOM_ALARM) string {
	if alarm == nil {
		return ""
	}
	return readCString(unsafe.Pointer(&alarm.byDevNumber[0]), int(C.MAX_DEV_NUMBER_LEN))
}

//export handleAlarmEventGo
func handleAlarmEventGo(lCommand C.LONG, pAlarmer *C.NET_DVR_ALARMER, pAlarmInfo *C.char, dwBufLen C.DWORD, pUser unsafe.Pointer) C.BOOL {
	_ = pUser
	expected := C.sizeof_NET_DVR_VIDEO_INTERCOM_ALARM
	if uintptr(dwBufLen) < uintptr(expected) {
		log.Printf("收到报警但数据长度不足，lCommand=%d, len=%d", int32(lCommand), uint32(dwBufLen))
		return C.TRUE
	}

	if lCommand != C.LONG(C.COMM_ALARM_RING) && lCommand != C.LONG(C.COMM_ALARM_VIDEO_INTERCOM) {
		return C.TRUE
	}

	alarm := (*C.NET_DVR_VIDEO_INTERCOM_ALARM)(unsafe.Pointer(pAlarmInfo))
	eventTime := convertTime(alarm.struTime)
	ip := alarmerIP(pAlarmer)
	devNumber := deviceNumber(alarm)

	log.Printf(
		"[COMM_ALARM_RING] IP=%s DevNo=%s AlarmType=%d IOTChan=%d Time=%s",
		ip,
		devNumber,
		byte(alarm.byAlarmType),
		uint32(alarm.dwIOTChannelNo),
		eventTime.Format(time.RFC3339),
	)

	return C.TRUE
}

