package service

import (
	"context"
	"sort"
	"strings"
	"sync"

	coreapi "base-admin/modules/core/api"
	msgapi "base-admin/modules/platform/api"
	wfapi "base-admin/modules/workflow/api"
	"base-admin/modules/workflow/model"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/ext"

	"github.com/google/uuid"
)

// Service 聚合工作流全部领域服务，并实现内核审批网关与各业务扩展注册契约。
type Service struct {
	k   *boot.Kernel
	org coreapi.OrgDirectory
	msg msgapi.Sender

	mu                sync.RWMutex
	bizHandlers       map[string]wfapi.BizHandler
	defaultBizHandler wfapi.BizHandler
	approverResolvers map[string]wfapi.ApproverResolverFunc
	bizObjects        map[string]wfapi.BizObjectOption
	bizDataLoaders    map[string]wfapi.BizDataLoaderFunc
	purgeHooks        []wfapi.PurgeHookFunc
}

func New(k *boot.Kernel, org coreapi.OrgDirectory, senders ...msgapi.Sender) *Service {
	var sender msgapi.Sender
	if len(senders) > 0 {
		sender = senders[0]
	}
	return &Service{
		k:                 k,
		org:               org,
		msg:               sender,
		bizHandlers:       make(map[string]wfapi.BizHandler),
		approverResolvers: make(map[string]wfapi.ApproverResolverFunc),
		bizObjects:        make(map[string]wfapi.BizObjectOption),
		bizDataLoaders:    make(map[string]wfapi.BizDataLoaderFunc),
	}
}

// 编译期断言。
var (
	_ ext.ApprovalGateway            = (*Service)(nil)
	_ wfapi.BizHandlerRegistry       = (*Service)(nil)
	_ wfapi.ApproverResolverRegistry = (*Service)(nil)
	_ wfapi.BizObjectRegistry        = (*Service)(nil)
	_ wfapi.BizDataLoaderRegistry    = (*Service)(nil)
	_ wfapi.PurgeHookRegistry        = (*Service)(nil)
)

// RegisterBizHandler 注册指定业务类型的同事务终态回调。
func (s *Service) RegisterBizHandler(bizType string, h wfapi.BizHandler) {
	key := strings.TrimSpace(bizType)
	if key == "" || h == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bizHandlers[key] = h
}

// RegisterDefaultBizHandler 注册兜底终态回调。
func (s *Service) RegisterDefaultBizHandler(h wfapi.BizHandler) {
	if h == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.defaultBizHandler = h
}

// RegisterApproverResolver 注册自定义审批人解析器。
func (s *Service) RegisterApproverResolver(key string, fn wfapi.ApproverResolverFunc) {
	k := strings.TrimSpace(key)
	if k == "" || fn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.approverResolvers[k] = fn
}

func (s *Service) getApproverResolver(key string) (wfapi.ApproverResolverFunc, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn, ok := s.approverResolvers[strings.TrimSpace(key)]
	return fn, ok
}

// RegisterBizObject 注册业务对象及其默认展示字段。
func (s *Service) RegisterBizObject(opt wfapi.BizObjectOption) {
	code := strings.TrimSpace(opt.Code)
	if code == "" {
		return
	}
	opt.Code = code
	if strings.TrimSpace(opt.Name) == "" {
		opt.Name = code
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bizObjects[code] = opt
}

// RegisterBizDataLoader 注册实例详情业务数据加载器。
func (s *Service) RegisterBizDataLoader(bizType string, fn wfapi.BizDataLoaderFunc) {
	key := strings.TrimSpace(bizType)
	if key == "" || fn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bizDataLoaders[key] = fn
}

// RegisterPurgeHook 注册终态实例物理清理时的业务解绑钩子。
func (s *Service) RegisterPurgeHook(fn wfapi.PurgeHookFunc) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeHooks = append(s.purgeHooks, fn)
}

func (s *Service) runPurgeHooks(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	s.mu.RLock()
	hooks := append([]wfapi.PurgeHookFunc(nil), s.purgeHooks...)
	s.mu.RUnlock()
	for _, fn := range hooks {
		if err := fn(ctx, ids); err != nil {
			return err
		}
	}
	return nil
}

// ListBizObjects 返回已注册业务对象列表（按 module、code 排序）。
func (s *Service) ListBizObjects() []wfapi.BizObjectOption {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]wfapi.BizObjectOption, 0, len(s.bizObjects))
	for _, opt := range s.bizObjects {
		out = append(out, opt)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func (s *Service) getBizObject(code string) (wfapi.BizObjectOption, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	opt, ok := s.bizObjects[strings.TrimSpace(code)]
	return opt, ok
}

func (s *Service) validateBizType(code string) bool {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.bizObjects) == 0 {
		return false
	}
	_, ok := s.bizObjects[trimmed]
	return ok
}

func (s *Service) loadBizData(ctx context.Context, inst *model.WfInstance) any {
	if inst == nil || inst.BizID == nil || strings.TrimSpace(inst.BizType) == "" {
		return nil
	}
	s.mu.RLock()
	loader, ok := s.bizDataLoaders[inst.BizType]
	s.mu.RUnlock()
	if !ok || loader == nil {
		return nil
	}
	data, err := loader(ctx, *inst.BizID)
	if err != nil {
		return nil
	}
	return data
}

// invokeBizHandler 在审批终态的同一事务内同步调用业务回调。
func (s *Service) invokeBizHandler(txCtx context.Context, inst *model.WfInstance, status, comment string, operatorID uuid.UUID, operatorName string) error {
	s.mu.RLock()
	h := s.bizHandlers[inst.BizType]
	if h == nil {
		h = s.defaultBizHandler
	}
	s.mu.RUnlock()
	if h == nil {
		return nil
	}
	ev := wfapi.CompletedEvent{
		InstanceID:   inst.ID,
		DefKey:       inst.DefKey,
		BizType:      inst.BizType,
		BizID:        inst.BizID,
		Status:       status,
		Comment:      comment,
		OperatorID:   operatorID,
		OperatorName: operatorName,
		FormData:     map[string]any(inst.FormData),
	}
	switch status {
	case wfapi.StatusApproved:
		return h.OnApproved(txCtx, ev)
	case wfapi.StatusRejected:
		return h.OnRejected(txCtx, ev)
	case wfapi.StatusWithdrawn:
		return h.OnWithdrawn(txCtx, ev)
	case wfapi.StatusTerminated:
		return h.OnTerminated(txCtx, ev)
	default:
		return nil
	}
}
