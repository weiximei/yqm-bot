package testingworkbench

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/assetyaml"
)

// journalDoc 只记录还未结算的项目文件替换，索引提交时同时清空。
const journalDoc documentKind = "definition-journal"

// sourceChange 记录回滚所需原件和唯一允许恢复的后像。
type sourceChange struct {
	Path   string // 服务生成的相对路径。
	Before string // 原文，缺失时为空。
	Exists bool   // 区分空文件与未创建。
	After  string // 本批目标原文。
}

// sourceJournal 是同一项目有序的文件事务。
type sourceJournal struct {
	ID        string         // 项目身份。
	Directory string         // 本机登记目录。
	Files     []sourceChange // 尚未提交的替换。
}

// definitionWrite 表示与本次文件替换一起提交的本地索引。
type definitionWrite struct {
	kind  documentKind // 记录类别。
	id    string       // 服务生成的身份。
	value any          // 已校验领域对象。
}

// commitDefinitions 先写恢复日志，逐项核对原件后替换，最后一次性提交索引及生效指针。调用方持锁。
func (s *Service) commitDefinitions(ctx context.Context, p Project, changes []sourceChange, writes []definitionWrite) error {
	var pending sourceJournal
	if err := s.repo.get(ctx, journalDoc, p.ID, &pending); err != nil && !errors.Is(err, ErrMissing) {
		return err
	}
	if len(pending.Files) > 0 {
		return invalid("上次写入尚待恢复，请核对外部修改")
	}
	journal := sourceJournal{p.ID, p.Directory, changes}
	if err := s.repo.save(ctx, journalDoc, p.ID, journal); err != nil {
		return err
	}
	var err error
	applied := 0
	for i, c := range changes {
		var raw []byte
		raw, err = s.files.ReadProjectFile(p.Directory, c.Path, assetyaml.MaxBytes)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			break
		}
		if (err == nil) != c.Exists || string(raw) != c.Before {
			err = fmt.Errorf("%s 已在外部变化: %w", c.Path, ErrConflict)
			break
		}
		if err = ctx.Err(); err != nil {
			break
		}
		if c.Exists && c.Before == c.After {
			continue
		}
		if err = s.files.SaveProjectFile(p.Directory, c.Path, []byte(c.After)); err != nil {
			break
		}
		applied = i + 1
	}
	// 同步失败只恢复已经替换的文件，不能删除并发写入的同内容文件。
	journal.Files = journal.Files[:applied]
	if err == nil {
		err = s.repo.commitIndex(ctx, p.ID, writes)
	}
	if err == nil {
		return nil
	}
	cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return errors.Join(err, s.restoreSources(cleanup, journal))
}

// restoreSources 仅回滚仍与本批写入完全相同的文件。保留独立外改并返回冲突。
func (s *Service) restoreSources(ctx context.Context, j sourceJournal) error {
	var conflict error
	for _, c := range j.Files {
		raw, err := s.files.ReadProjectFile(j.Directory, c.Path, assetyaml.MaxBytes)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if (err == nil) == c.Exists && string(raw) == c.Before {
			continue
		}
		if err != nil || string(raw) != c.After {
			conflict = fmt.Errorf("%s 存在外部修改，请重新核对: %w", c.Path, ErrConflict)
			continue
		}
		if c.Exists {
			err = s.files.SaveProjectFile(j.Directory, c.Path, []byte(c.Before))
		} else {
			err = s.files.RemoveProjectFile(j.Directory, c.Path)
		}
		if err != nil {
			return err
		}
	}
	return errors.Join(conflict, s.repo.commitIndex(ctx, j.ID, nil))
}
