import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Info, X } from 'lucide-react';
import { AdvancedCopyConfirmView } from '@/components/AdvancedCopyConfirmView';
import { AnnouncementDrawer, UrgentAnnouncementModal } from '@/components/AnnouncementDrawer';
import { AuthView } from '@/components/AuthView';
import { HistoryLibraryView } from '@/components/HistoryLibraryView';
import { OzonCreationStudio } from '@/components/OzonCreationStudio';
import { QuotaCenterView } from '@/components/QuotaCenterView';
import { RedeemModal } from '@/components/RedeemModal';
import { ResultStudioView } from '@/components/ResultStudioView';
import { SecondarySidebar } from '@/components/SecondarySidebar';
import { SettingsView } from '@/components/SettingsView';
import { SupportGroupModal } from '@/components/SupportGroupModal';
import { TitleBar } from '@/components/TitleBar';
import { ToolRail } from '@/components/ToolRail';
import { UpdateOverlay } from '@/components/UpdateOverlay';
import { apiClient } from '@/services/apiClient';
import { applyBackendRunDTO } from '@/services/apiMappers';
import { isLiveBackendEnabled } from '@/services/httpTransport';
import { tauriBridge } from '@/services/tauriBridge';
import type {
  ActiveRoute,
  AnnouncementItem,
  AppUpdateInfo,
  ProjectRecord,
  QuotaLedgerItem,
  QuotaSummary,
  SupportGroupItem,
  ThemeMode,
  UserProfile,
} from '@/types/domain';

function createBlankProject(userId: string): ProjectRecord {
  const now = Date.now();
  return {
    id: `proj-${now}`,
    userId,
    name: '新建 Ozon 商品',
    ozonProduct: {
      title: '',
      specifications: '',
      saleMode: 'regular',
      saleQuantity: '',
      multipackMember: { id: 'm-1', name: '', quantity: 2, unit: '件' },
      bundleMembers: [
        { id: 'b-1', name: '', quantity: 1, unit: '件' },
        { id: 'b-2', name: '', quantity: 1, unit: '件' },
      ],
    },
    references: [],
    userDirection: '',
    heroCount: 5,
    detailCount: 0,
    advancedMode: false,
    analysis: null,
    runStatus: 'DRAFT',
    sections: [],
    isCachedLocally: false,
    cachedBytes: 0,
    expiresAt: new Date(now + 7 * 24 * 3600 * 1000).toISOString(),
    createdAt: new Date(now).toISOString(),
    updatedAt: new Date(now).toISOString(),
  };
}

export const App: React.FC = () => {
  const [user, setUser] = useState<UserProfile | null>(null);
  const [theme, setTheme] = useState<ThemeMode>('dark');
  const [activeToolId, setActiveToolId] = useState('ozon-detail-studio');
  const [activeRoute, setActiveRoute] = useState<ActiveRoute>('studio');
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);

  const [quota, setQuota] = useState<QuotaSummary>({ availableQuota: 48, frozenQuota: 0, totalGenerated: 0 });
  const [ledger, setLedger] = useState<QuotaLedgerItem[]>([]);
  const [projects, setProjects] = useState<ProjectRecord[]>([]);
  const [draftProject, setDraftProject] = useState<ProjectRecord | null>(null);
  const [activeProjectId, setActiveProjectId] = useState<string | null>(null);

  const [announcements, setAnnouncements] = useState<AnnouncementItem[]>([]);
  const [readAnnouncementIds, setReadAnnouncementIds] = useState<string[]>([]);
  const [dismissedBannerId, setDismissedBannerId] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);

  const [supportGroups, setSupportGroups] = useState<SupportGroupItem[]>([]);
  const [selectedGroup, setSelectedGroup] = useState<SupportGroupItem | null>(null);
  const [redeemOpen, setRedeemOpen] = useState(false);
  const [updateInfo, setUpdateInfo] = useState<AppUpdateInfo>({ available: false, currentVersion: '1.0.0', isForce: false });
  const [updateModalOpen, setUpdateModalOpen] = useState(false);

  const [analyzing, setAnalyzing] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [bannerMsg, setBannerMsg] = useState<string | null>(null);

  // Sync theme attribute on root element
  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
  }, [theme]);

  // Restore saved theme and check stored auth session
  useEffect(() => {
    void tauriBridge.getLocalSetting('theme').then((saved) => {
      if (saved === 'light' || saved === 'dark' || saved === 'system') {
        setTheme(saved);
      }
    });
    void tauriBridge.loadTokens().then((tokens) => {
      if (tokens) {
        void apiClient.restoreSessionTokens(tokens);
        setUser({ id: tokens.userId, phone: '13812348888', maskedPhone: '138****8888' });
      }
    });
  }, []);

  // Load workspace bootstrap data upon authentication
  useEffect(() => {
    if (!user) return;
    let mounted = true;
    void (async () => {
      const data = await apiClient.getBootstrapData();
      const readIds = await tauriBridge.announcementListRead(user.id);
      if (!mounted) return;
      setQuota(data.quota);
      setLedger(data.ledger);
      setProjects(data.projects);
      setAnnouncements(data.announcements);
      setSupportGroups(data.supportGroups);
      setUpdateInfo(data.updateInfo);
      setReadAnnouncementIds(readIds);
      setDraftProject(createBlankProject(user.id));
    })();
    return () => {
      mounted = false;
    };
  }, [user]);

  const activeProject = useMemo(() => {
    if (activeProjectId) {
      return projects.find((p) => p.id === activeProjectId) ?? draftProject;
    }
    return draftProject;
  }, [activeProjectId, projects, draftProject]);

  const sseSubsRef = useRef<Map<string, () => void>>(new Map());

  const activeRunsSignature = useMemo(
    () =>
      projects
        .flatMap((p) => {
          const items: string[] = [];
          if (p.runId && (p.runStatus === 'PENDING' || p.runStatus === 'RUNNING')) {
            items.push(`${p.id}:${p.runId}:${p.runStatus}`);
          }
          for (const sec of p.sections) {
            if (sec.activeRunId && (sec.status === 'queued' || sec.status === 'generating')) {
              items.push(`${p.id}:${sec.activeRunId}:${sec.status}`);
            }
          }
          return items;
        })
        .sort()
        .join('|'),
    [projects],
  );

  // Live backend multi-run SSE subscription + queue position polling
  useEffect(() => {
    let cancelled = false;
    const desired = new Map<string, { projectId: string; runId: string; isPending: boolean }>();
    for (const p of projects) {
      if (p.runId && (p.runStatus === 'PENDING' || p.runStatus === 'RUNNING')) {
        desired.set(`${p.id}:${p.runId}`, {
          projectId: p.id,
          runId: p.runId,
          isPending: p.runStatus === 'PENDING',
        });
      }
      for (const sec of p.sections) {
        if (sec.activeRunId && (sec.status === 'queued' || sec.status === 'generating')) {
          desired.set(`${p.id}:${sec.activeRunId}`, {
            projectId: p.id,
            runId: sec.activeRunId,
            isPending: sec.status === 'queued',
          });
        }
      }
    }

    for (const [key, unsub] of sseSubsRef.current.entries()) {
      if (!desired.has(key)) {
        unsub();
        sseSubsRef.current.delete(key);
      }
    }

    let pollTimer: number | undefined;
    void isLiveBackendEnabled().then((live) => {
      if (cancelled || !live) return;

      for (const [key, entry] of desired.entries()) {
        if (sseSubsRef.current.has(key)) continue;
        const { projectId, runId } = entry;

        const hydrateWaitingRun = () => {
          void apiClient.getRun(projectId, runId).then((run) => {
            setProjects((prev) => prev.map((p) => (p.id === projectId ? applyBackendRunDTO(p, run) : p)));
            if (
              projectId === activeProjectId &&
              (run.status === 'WAITING_INPUT' || run.status === 'WAITING_PROMPTS')
            ) {
              setActiveRoute('confirm-copy');
            }
          });
        };

        const unsub = apiClient.subscribeRunEvents(
          projectId,
          runId,
          (ev) => {
            setProjects((prev) =>
              prev.map((p) => (p.id === projectId ? apiClient.applyRunEventToProject(p, ev) : p)),
            );
            if (ev.type === 'image_ready' && ev.assetId && ev.downloadUrl && user) {
              const targetProj = projects.find((p) => p.id === projectId);
              void tauriBridge.cacheStoreFromUrl({
                userId: user.id,
                projectId,
                assetId: ev.assetId,
                url: ev.downloadUrl,
                cloudExpiresAt: Math.floor(
                  new Date(targetProj?.expiresAt || Date.now() + 7 * 86400 * 1000).getTime() / 1000,
                ),
              });
            }
            if (
              ev.type === 'run_waiting' ||
              ev.status === 'WAITING_INPUT' ||
              ev.status === 'WAITING_PROMPTS'
            ) {
              hydrateWaitingRun();
            }
            if (ev.type === 'image_ready' || ev.type === 'image_failed' || ev.type === 'run_completed') {
              void apiClient.getQuotaSnapshot().then((snap) => {
                setQuota(snap.quota);
                setLedger(snap.ledger);
              });
            }
          },
          (snapshot) => {
            setProjects((prev) =>
              prev.map((p) => (p.id === projectId ? applyBackendRunDTO(p, snapshot) : p)),
            );
            if (
              projectId === activeProjectId &&
              (snapshot.status === 'WAITING_INPUT' || snapshot.status === 'WAITING_PROMPTS')
            ) {
              setActiveRoute('confirm-copy');
            }
          },
        );
        sseSubsRef.current.set(key, unsub);
      }

      const pendingRuns = [...desired.values()].filter((d) => d.isPending);
      if (pendingRuns.length > 0) {
        pollTimer = window.setInterval(() => {
          for (const item of pendingRuns) {
            void apiClient.getRun(item.projectId, item.runId).then((run) => {
              setProjects((prev) =>
                prev.map((p) => (p.id === item.projectId ? applyBackendRunDTO(p, run) : p)),
              );
            });
          }
        }, 3000);
      }
    });

    return () => {
      cancelled = true;
      if (pollTimer !== undefined) window.clearInterval(pollTimer);
    };
  }, [activeRunsSignature, activeProjectId, user]);

  useEffect(() => {
    const subs = sseSubsRef.current;
    return () => {
      for (const unsub of subs.values()) unsub();
      subs.clear();
    };
  }, []);

  // Sandbox progressive slot simulation when backend is offline
  useEffect(() => {
    if (!activeProject) return;
    const queuedSlot = activeProject.sections.find((s) => s.status === 'queued');
    const generatingSlot = activeProject.sections.find((s) => s.status === 'generating');
    if (!queuedSlot && !generatingSlot) return;

    let cancelled = false;
    let sandboxTimer: number | undefined;

    void isLiveBackendEnabled().then((live) => {
      if (cancelled || live) return;
      if (generatingSlot) {
        sandboxTimer = window.setTimeout(() => {
          void apiClient.completeSectionSlot(activeProject.id, generatingSlot.id, false).then((res) => {
            setProjects((prev) => prev.map((p) => (p.id === res.project.id ? res.project : p)));
            setQuota(res.quota);
            setLedger(res.ledger);
          });
        }, 650);
      } else if (queuedSlot) {
        sandboxTimer = window.setTimeout(() => {
          void apiClient.advanceQueuedSectionSlot(activeProject.id, queuedSlot.id).then((updated) => {
            if (updated) {
              setProjects((prev) => prev.map((p) => (p.id === updated.id ? updated : p)));
            }
          });
        }, 500);
      }
    });

    return () => {
      cancelled = true;
      if (sandboxTimer !== undefined) window.clearTimeout(sandboxTimer);
    };
  }, [activeProject]);

  const handleChangeTheme = (next: ThemeMode) => {
    setTheme(next);
    void tauriBridge.setLocalSetting('theme', next);
  };

  const handleLogout = () => {
    void apiClient.logout();
    setUser(null);
  };

  const handleRedeem = async (code: string) => {
    const res = await apiClient.redeemCode(code);
    setQuota(res.quota);
    setLedger(res.ledger);
    return res.result;
  };

  const handleMarkAnnouncementRead = (id: string) => {
    if (!user) return;
    void tauriBridge.announcementMarkRead(user.id, id);
    setReadAnnouncementIds((prev) => (prev.includes(id) ? prev : [...prev, id]));
  };

  if (!user) {
    return <AuthView onAuthenticated={(u) => setUser(u)} />;
  }

  const unreadCount = announcements.filter((a) => !readAnnouncementIds.includes(a.id)).length;
  const topBanner = announcements.find(
    (a) => a.displayMode === 'banner' && a.id !== dismissedBannerId && !readAnnouncementIds.includes(a.id),
  );
  const urgentModal =
    announcements.find((a) => a.displayMode === 'modal' && !readAnnouncementIds.includes(a.id)) ?? null;

  const breadcrumbMap: Record<ActiveRoute, string> = {
    studio: 'Ozon 一键详情图 > 新建商品',
    'confirm-copy': 'Ozon 一键详情图 > 俄语文案方案确认',
    result: `Ozon 一键详情图 > ${activeProject?.name || '作品精修室'}`,
    library: '全局 > 历史作品库',
    quota: '全局 > 额度中心',
    settings: '全局 > 系统设置',
  };

  const handleOpenProject = (proj: ProjectRecord) => {
    setActiveProjectId(proj.id);
    if (proj.sections.length === 0 && !proj.id.startsWith('proj-')) {
      void apiClient.getProjectDetail(proj.id).then((full) => {
        if (!full) return;
        setProjects((prev) => prev.map((p) => (p.id === full.id ? full : p)));
        if (full.sections.length > 0) {
          setActiveRoute('result');
        } else {
          setActiveRoute('studio');
        }
      });
      setActiveRoute('result');
      return;
    }

    if (proj.runStatus === 'WAITING_PROMPTS' || proj.runStatus === 'WAITING_INPUT') {
      setActiveRoute('confirm-copy');
    } else if (proj.sections.length > 0) {
      setActiveRoute('result');
    } else {
      setDraftProject(proj);
      setActiveProjectId(null);
      setActiveRoute('studio');
    }
  };

  const handleStartNew = () => {
    setActiveProjectId(null);
    setDraftProject(createBlankProject(user.id));
    setActiveRoute('studio');
  };

  const handleAnalyze = async () => {
    if (!activeProject) return;
    setAnalyzing(true);
    setBannerMsg(null);
    try {
      const res = await apiClient.analyzeProject(activeProject);
      if (activeProjectId) {
        setProjects((prev) => prev.map((p) => (p.id === res.project.id ? res.project : p)));
      } else {
        setDraftProject(res.project);
      }
    } catch (err) {
      setBannerMsg(err instanceof Error ? err.message : '识别失败');
    } finally {
      setAnalyzing(false);
    }
  };

  const handleStartRun = async () => {
    if (!activeProject) return;
    setSubmitting(true);
    setBannerMsg(null);
    try {
      const res = await apiClient.startGenerationRun(activeProject);
      setQuota(res.quota);
      setLedger(res.ledger);
      setProjects((prev) => [res.project, ...prev.filter((p) => p.id !== res.project.id)]);
      setActiveProjectId(res.project.id);
      if (res.project.runStatus === 'WAITING_PROMPTS' || res.project.runStatus === 'WAITING_INPUT') {
        setActiveRoute('confirm-copy');
      } else {
        setActiveRoute('result');
      }
    } catch (err) {
      setBannerMsg(err instanceof Error ? err.message : '发起生图失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', width: '100vw', height: '100vh', overflow: 'hidden', background: 'var(--bg-window)' }}>
      {/* 1. 44px Unified TitleBar */}
      <TitleBar
        breadcrumb={breadcrumbMap[activeRoute]}
        user={user}
        quota={quota}
        unreadAnnouncementCount={unreadCount}
        updateInfo={updateInfo}
        onOpenAnnouncements={() => setDrawerOpen(true)}
        onOpenRedeem={() => setRedeemOpen(true)}
        onNavigate={(r) => setActiveRoute(r)}
        onOpenUpdateModal={() => setUpdateModalOpen(true)}
        onLogout={handleLogout}
      />

      {/* Top Announcement Banner */}
      {topBanner && (
        <div
          className="banner-strip"
          style={{
            padding: '7px 16px',
            background: 'var(--banner-bg)',
            borderBottom: '1px solid var(--banner-border)',
            color: 'var(--banner-text)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            fontSize: 12.5,
          }}
        >
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
            <Info size={14} style={{ color: 'var(--brand-primary-hover)', flexShrink: 0 }} />
            <strong style={{ whiteSpace: 'nowrap' }}>{topBanner.title}</strong>
            <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', opacity: 0.9 }}>
              — {topBanner.bodyMd.replace(/\*\*/g, '')}
            </span>
          </span>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexShrink: 0 }}>
            <button
              type="button"
              onClick={() => setDrawerOpen(true)}
              className="pill-btn"
              style={{ fontWeight: 600, fontSize: 12, color: 'var(--brand-primary-hover)', padding: '2px 8px' }}
            >
              详情 →
            </button>
            <button
              type="button"
              aria-label="关闭公告横幅"
              className="pill-btn"
              style={{ padding: 4, display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}
              onClick={() => {
                setDismissedBannerId(topBanner.id);
                handleMarkAnnouncementRead(topBanner.id);
              }}
            >
              <X size={14} />
            </button>
          </div>
        </div>
      )}

      {bannerMsg && (
        <div
          className="banner-strip"
          style={{
            padding: '7px 16px',
            background: 'var(--semantic-danger-bg)',
            color: 'var(--semantic-danger)',
            fontSize: 12.5,
            display: 'flex',
            justifyContent: 'space-between',
          }}
        >
          <span>{bannerMsg}</span>
          <button type="button" onClick={() => setBannerMsg(null)}>关闭</button>
        </div>
      )}

      {/* Main 3-Pane Body: ToolRail + SecondarySidebar + Fluid Workspace */}
      <div style={{ flex: 1, minHeight: 0, display: 'flex', overflow: 'hidden' }}>
        <ToolRail
          activeToolId={activeToolId}
          activeRoute={activeRoute}
          onSelectTool={(id) => {
            setActiveToolId(id);
            setActiveRoute('studio');
          }}
          onSelectGlobalRoute={(r) => setActiveRoute(r)}
        />

        <SecondarySidebar
          collapsed={sidebarCollapsed}
          onToggleCollapse={() => setSidebarCollapsed((c) => !c)}
          projects={projects}
          activeProjectId={activeProjectId}
          supportGroups={supportGroups}
          onCreateNew={handleStartNew}
          onSelectProject={handleOpenProject}
          onSelectSupportGroup={(g) => setSelectedGroup(g)}
        />

        <div style={{ flex: 1, minWidth: 0, minHeight: 0, overflow: 'hidden', background: 'var(--bg-workspace)' }}>
          <div key={activeRoute} className="view-enter" style={{ height: '100%', width: '100%', overflow: 'hidden' }}>
          {activeRoute === 'studio' && activeProject && (
            <OzonCreationStudio
              project={activeProject}
              quota={quota}
              analyzing={analyzing}
              startingRun={submitting}
              onChangeProject={(next) => {
                if (activeProjectId) {
                  setProjects((prev) => prev.map((p) => (p.id === next.id ? next : p)));
                } else {
                  setDraftProject(next);
                }
              }}
              onAnalyze={handleAnalyze}
              onStartRun={handleStartRun}
              onOpenRedeem={() => setRedeemOpen(true)}
            />
          )}

          {activeRoute === 'confirm-copy' && activeProject && (
            <AdvancedCopyConfirmView
              project={activeProject}
              submitting={submitting}
              onBackToStudio={() => setActiveRoute('studio')}
              onSubmitAnswer={async (payload) => {
                setSubmitting(true);
                try {
                  const updated = await apiClient.submitWaitingAnswer(activeProject, payload);
                  setProjects((prev) => prev.map((p) => (p.id === updated.id ? updated : p)));
                  if (updated.runStatus === 'RUNNING') setActiveRoute('result');
                } finally {
                  setSubmitting(false);
                }
              }}
              onConfirmCopy={async (edits) => {
                setSubmitting(true);
                try {
                  const updated = await apiClient.confirmAdvancedCopy(activeProject, edits);
                  setProjects((prev) => prev.map((p) => (p.id === updated.id ? updated : p)));
                  setActiveRoute('result');
                } finally {
                  setSubmitting(false);
                }
              }}
            />
          )}

          {activeRoute === 'result' && activeProject && (
            <ResultStudioView
              project={activeProject}
              onBackToLibrary={() => setActiveRoute('library')}
              onCloneNewSet={(proj) => {
                void apiClient.cloneProject(proj.id).then((clonedRemote) => {
                  if (clonedRemote) {
                    setProjects((prev) => [clonedRemote, ...prev]);
                    setActiveProjectId(clonedRemote.id);
                    setActiveRoute('studio');
                    return;
                  }
                  const cloned = createBlankProject(user.id);
                  cloned.name = `${proj.name} (新套)`;
                  cloned.ozonProduct = proj.ozonProduct;
                  cloned.references = proj.references;
                  cloned.heroCount = proj.heroCount;
                  cloned.detailCount = proj.detailCount;
                  setActiveProjectId(null);
                  setDraftProject(cloned);
                  setActiveRoute('studio');
                });
              }}
              onRegenerateSection={async (_projectId, sectionId, mode, instruction) => {
                const res = await apiClient.regenerateSection(activeProject, sectionId, mode, instruction);
                setProjects((prev) => prev.map((p) => (p.id === res.project.id ? res.project : p)));
                setQuota(res.quota);
                setLedger(res.ledger);
              }}
              onActivateVersion={async (_projectId, sectionId, assetId) => {
                const updated = await apiClient.activateVersion(activeProject, sectionId, assetId);
                setProjects((prev) => prev.map((p) => (p.id === updated.id ? updated : p)));
              }}
            />
          )}

          {activeRoute === 'library' && (
            <HistoryLibraryView
              projects={projects}
              onOpenProject={handleOpenProject}
              onPullFromCloud={(id) => {
                setProjects((prev) =>
                  prev.map((p) => (p.id === id ? { ...p, isCachedLocally: true, cachedBytes: 6_200_000 } : p)),
                );
              }}
              onDeleteProject={async (id) => {
                const remaining = await apiClient.deleteProjectCloud(id);
                setProjects(remaining);
                if (activeProjectId === id) setActiveProjectId(null);
              }}
              onCreateNew={handleStartNew}
            />
          )}

          {activeRoute === 'quota' && (
            <QuotaCenterView
              quota={quota}
              ledger={ledger}
              onRedeem={handleRedeem}
            />
          )}

          {activeRoute === 'settings' && (
            <SettingsView
              user={user}
              theme={theme}
              onChangeTheme={handleChangeTheme}
              onCheckUpdates={async () => {
                const info = await apiClient.checkUpdates();
                setUpdateInfo(info);
                if (info.available) setUpdateModalOpen(true);
              }}
              onLogout={handleLogout}
            />
          )}
          </div>
        </div>
      </div>

      {/* Modals & Drawers */}
      <SupportGroupModal
        group={selectedGroup}
        onClose={() => setSelectedGroup(null)}
        onRefreshQr={async () => {
          const updated = await apiClient.refreshSupportGroups();
          setSupportGroups(updated);
          if (selectedGroup) {
            setSelectedGroup(updated.find((g) => g.id === selectedGroup.id) ?? null);
          }
        }}
      />

      <RedeemModal
        open={redeemOpen}
        onClose={() => setRedeemOpen(false)}
        onRedeem={handleRedeem}
      />

      <AnnouncementDrawer
        open={drawerOpen}
        announcements={announcements}
        readIds={readAnnouncementIds}
        onClose={() => setDrawerOpen(false)}
        onMarkRead={handleMarkAnnouncementRead}
      />

      <UrgentAnnouncementModal
        announcement={urgentModal}
        onAcknowledge={handleMarkAnnouncementRead}
      />

      <UpdateOverlay
        updateInfo={updateInfo}
        modalOpen={updateModalOpen}
        onCloseBubble={() => setUpdateModalOpen(false)}
        onOpenModal={() => setUpdateModalOpen(true)}
        onInstallUpdate={() => {
          setUpdateInfo((u) => ({ ...u, downloading: true, downloadPercent: 65 }));
          void tauriBridge.checkUpdates(true).then(() => {
            setUpdateInfo((u) => ({ ...u, downloading: false, downloadPercent: 100, available: false }));
            setUpdateModalOpen(false);
          });
        }}
      />
    </div>
  );
};
