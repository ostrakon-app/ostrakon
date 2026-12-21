import {
  AlertTriangle,
  ArrowRightLeft,
  Check,
  Copy,
  Eye,
  Link2,
  Settings,
  Sliders,
  Trash2,
  Users,
  X,
} from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { Invitation } from '@/domain/entities/Invitation';
import { TriggerWithStats } from '@/domain/entities/Trigger';
import { TriggerAccess } from '@/domain/entities/TriggerAccess';
import { SettingsSection } from '@/presentation/components/features/settings';
import { TriggerOwnerBadge } from '@/presentation/components/features/TriggerOwnerBadge';
import { TriggerVisibilitySelector } from '@/presentation/components/features/TriggerVisibilitySelector';
import { Badge } from '@/presentation/components/ui/Badge';
import { Button } from '@/presentation/components/ui/Button';
import { ColorPicker } from '@/presentation/components/ui/ColorPicker';
import { ConfirmDialog } from '@/presentation/components/ui/ConfirmDialog';
import { Select } from '@/presentation/components/ui/Select';
import { Toggle } from '@/presentation/components/ui/Toggle';
import { useColorOptions } from '@/presentation/hooks/useColorOptions';
import { useGroups } from '@/presentation/hooks/useGroups';
import { useInvitations, useCreateInvitation, useDeleteInvitation } from '@/presentation/hooks/useInvitations';
import { usePlansEnabled } from '@/presentation/hooks/usePlansEnabled';
import { usePublicTriggersEnabled } from '@/presentation/hooks/usePublicTriggersEnabled';
import { useTenants } from '@/presentation/hooks/useTenants';
import {
  useGrantAccess,
  useGrantCandidates,
  useRevokeAccess,
  useTriggerAccess,
} from '@/presentation/hooks/useTriggerAccess';
import { useDeleteTrigger, useTransferTrigger, useUpdateTrigger } from '@/presentation/hooks/useTriggers';
import { useAuthStore } from '@/presentation/stores/authStore';
import { useEditTriggerViewModel } from '@/presentation/viewModels/useEditTriggerViewModel';
import { DEFAULT_SHARING_PERMISSIONS, SHARING_PERMISSIONS } from '@/shared/constants/permissions';
import { resolveChartColor } from '@/shared/utils/chartColor';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { isValidSlug, SLUG_MAX_LENGTH, SLUG_MIN_LENGTH } from './triggerUtils';

const SECTIONS = [
  { id: 'general', labelKey: 'settings.nav.general', icon: Settings },
  { id: 'visibility', labelKey: 'settings.nav.visibility', icon: Eye },
  { id: 'event-mode', labelKey: 'settings.nav.eventMode', icon: Sliders },
  { id: 'access', labelKey: 'settings.nav.access', icon: Users },
  { id: 'invitations', labelKey: 'settings.nav.invitations', icon: Link2 },
  { id: 'ownership', labelKey: 'settings.nav.ownership', icon: ArrowRightLeft },
  { id: 'danger-zone', labelKey: 'settings.nav.dangerZone', icon: AlertTriangle },
] as const;

// Sharing, invitations, ownership and deletion all call PermissionService.IsOwner
// server-side, so a `manage` grantee would only get 403s from them.
const OWNER_ONLY_SECTIONS = new Set<string>([
  'access',
  'invitations',
  'ownership',
  'danger-zone',
]);

const EXPIRATION_OPTIONS = [
  { hours: 24, labelKey: 'settings.invitations.expiration.1day' },
  { hours: 168, labelKey: 'settings.invitations.expiration.7days' },
  { hours: 720, labelKey: 'settings.invitations.expiration.30days' },
];

// The sharing API only accepts these four permissions (domain.ValidatePermissions).
const GRANTABLE_PERMISSIONS = SHARING_PERMISSIONS.filter((permission) =>
  ['read', 'stats', 'hit', 'manage'].includes(permission.key)
);

// Quota usage is coloured by how close the limit is: muted below 70%, warning
// from 70%, error from 90%. Matches the design's per-row `q.fg` threshold.
const quotaTone = (percentage: number): { text: string; bar: string } => {
  if (percentage >= 90) return { text: 'text-error', bar: 'bg-error' };
  if (percentage >= 70) return { text: 'text-warning', bar: 'bg-warning' };
  return { text: 'text-text-secondary', bar: 'bg-primary' };
};

const invitationStatus = (invitation: Invitation): 'used' | 'expired' | 'active' => {
  if (invitation.used) return 'used';
  if (new Date(invitation.expiresAt).getTime() < Date.now()) return 'expired';
  return 'active';
};

interface PermissionChipsProps {
  selected: string[];
  onToggle: (permission: string) => void;
}

const PermissionChips: React.FC<PermissionChipsProps> = ({ selected, onToggle }) => {
  const { t } = useTranslation('triggers');

  return (
    <div className="flex flex-wrap gap-1.5">
      {GRANTABLE_PERMISSIONS.map((permission) => {
        const active = selected.includes(permission.key);
        return (
          <button
            key={permission.key}
            type="button"
            aria-pressed={active}
            title={t(permission.descriptionKey)}
            onClick={() => onToggle(permission.key)}
            className={`rounded-full border px-2 py-0.5 font-mono text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
              active
                ? 'border-primary bg-primary/10 text-primary-text'
                : 'border-border text-text-secondary hover:border-border-hover hover:text-text-primary'
            }`}
          >
            {t(permission.labelKey)}
          </button>
        );
      })}
    </div>
  );
};

interface QuotaRowProps {
  label: string;
  field: string;
  current: number;
  limit?: number;
  onChange: (value: number | undefined) => void;
}

const QuotaRow: React.FC<QuotaRowProps> = ({ label, field, current, limit, onChange }) => {
  const { t } = useTranslation('triggers');
  const percentage = limit ? Math.min(100, Math.round((current / limit) * 100)) : 0;
  const tone = quotaTone(percentage);

  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-sm font-medium text-text-primary">
        {label} <span className="font-mono text-xs text-text-secondary">{field}</span>
      </span>
      <input
        type="number"
        min={1}
        aria-label={label}
        value={limit ?? ''}
        placeholder={t('settings.quota.noLimit')}
        onChange={(event) =>
          onChange(event.target.value ? parseInt(event.target.value, 10) : undefined)
        }
        className="w-full rounded-md border border-border bg-background px-3 py-2 font-mono text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
      />
      <div className="flex items-center justify-between gap-2 text-xs">
        <span className="text-text-secondary">{t('settings.quota.used', { current })}</span>
        <span className={`font-mono ${tone.text}`}>
          {limit ? `${current} / ${limit}` : t('settings.quota.noLimit')}
        </span>
      </div>
      <div className="h-1 overflow-hidden rounded-full bg-border">
        <div className={`h-1 rounded-full ${tone.bar}`} style={{ width: `${percentage}%` }} />
      </div>
    </div>
  );
};

interface TriggerSettingsTabProps {
  trigger: TriggerWithStats;
  /** Sharing, ownership and deletion are owner-only server-side. */
  canManageAccess: boolean;
}

export const TriggerSettingsTab: React.FC<TriggerSettingsTabProps> = ({
  trigger,
  canManageAccess,
}) => {
  const { t } = useTranslation('triggers');
  const colorOptions = useColorOptions();
  const navigate = useNavigate();
  // The public event quota is a plan limit: not applied, so not offered, when plans are off.
  const { plansEnabled } = usePlansEnabled();
  const { publicTriggersEnabled } = usePublicTriggersEnabled();
  const { format: formatDate } = useDateFormatter();
  const triggerId = trigger.id;

  const {
    name,
    setName,
    slug,
    setSlug,
    color,
    setColor,
    description,
    setDescription,
    tags,
    tagInput,
    setTagInput,
    handleAddTag,
    handleRemoveTag,
    handleSubmit,
    reset,
    isLoading,
    canSubmit,
    isPublic,
    setIsPublic,
    allowPublicEvents,
    setAllowPublicEvents,
    hourlyLimit,
    setHourlyLimit,
    dailyLimit,
    setDailyLimit,
    eventMode,
    setEventMode,
    maxBatchSize,
    setMaxBatchSize,
    eventModes,
    isMaxBatchSizeValid,
    maxBatchSizeMin,
    maxBatchSizeMax,
  } = useEditTriggerViewModel(triggerId, { onSuccess: () => undefined });

  const { data: accessList = [], isLoading: isAccessLoading } = useTriggerAccess(triggerId);
  const { data: invitations = [], isLoading: isInvitationsLoading } = useInvitations(triggerId);
  const { data: tenants = [] } = useTenants();
  const { data: groups = [] } = useGroups();
  const account = useAuthStore((state) => state.account);
  const updateTrigger = useUpdateTrigger();
  const grantAccess = useGrantAccess();
  const revokeAccess = useRevokeAccess();
  const createInvitation = useCreateInvitation();
  const deleteInvitation = useDeleteInvitation();
  const transferTrigger = useTransferTrigger();
  const deleteTrigger = useDeleteTrigger();

  const [accessAccountId, setAccessAccountId] = useState('');
  const [manualAccountEntry, setManualAccountEntry] = useState(false);
  const [accessPermissions, setAccessPermissions] = useState<string[]>(DEFAULT_SHARING_PERMISSIONS);
  const [invitationPermissions, setInvitationPermissions] = useState<string[]>(DEFAULT_SHARING_PERMISSIONS);
  const [invitationExpiration, setInvitationExpiration] = useState(24);
  const [freshInvitation, setFreshInvitation] = useState<Invitation | null>(null);
  const [copiedToken, setCopiedToken] = useState<string | null>(null);
  const [activeSection, setActiveSection] = useState<string>(SECTIONS[0].id);

  const [confirmDelete, setConfirmDelete] = useState(false);
  const [accessToRevoke, setAccessToRevoke] = useState<TriggerAccess | null>(null);
  const [invitationToRevoke, setInvitationToRevoke] = useState<Invitation | null>(null);
  const [confirmTransfer, setConfirmTransfer] = useState(false);
  const [transferType, setTransferType] = useState<'tenant' | 'account'>('tenant');
  const [transferTenantId, setTransferTenantId] = useState('');
  const [transferAccountId, setTransferAccountId] = useState('');
  const transferConfirmRef = useRef<HTMLDivElement>(null);

  // Candidate accounts are only fetched once the access section is opened: the
  // fan-out is one request per organization.
  const { candidates } = useGrantCandidates(activeSection === 'access');

  // `/trigger/:id` keeps this tab mounted while the next trigger loads, so a
  // confirmation opened on trigger A must not survive into trigger B.
  useEffect(() => {
    setConfirmTransfer(false);
    setTransferType('tenant');
    setTransferTenantId('');
    setTransferAccountId('');
    setFreshInvitation(null);
    setAccessToRevoke(null);
    setInvitationToRevoke(null);
    setConfirmDelete(false);
    setAccessAccountId('');
    setManualAccountEntry(false);
  }, [triggerId]);

  useEffect(() => {
    if (confirmTransfer) transferConfirmRef.current?.focus();
  }, [confirmTransfer]);

  const trimmedSlug = slug.trim();
  const slugError = trimmedSlug.length > 0 && !isValidSlug(trimmedSlug);
  // The app uses HashRouter and the public page resolves by trigger ID.
  const publicUrl = `${window.location.origin}/#/explore/${trigger.id}`;
  const transferTargetId = transferType === 'tenant' ? transferTenantId : transferAccountId.trim();
  const transferTargetLabel =
    transferType === 'tenant'
      ? (tenants.find((tenant) => tenant.id === transferTenantId)?.name ?? '')
      : transferAccountId.trim();

  // Accounts that can still be granted access: organization members the caller
  // can resolve, minus the caller and the accounts that already have access.
  const grantCandidates = candidates.filter(
    (candidate) =>
      candidate.accountId !== account?.id &&
      !accessList.some((access) => access.accountId === candidate.accountId)
  );
  const showCandidateSelect = grantCandidates.length > 0 && !manualAccountEntry;

  // The nav mirrors the section currently in view; the danger zone is styled
  // like the other items, only the card carries the error colour.
  useEffect(() => {
    if (typeof IntersectionObserver === 'undefined') return;
    const elements = SECTIONS.map((section) =>
      document.getElementById(`trigger-settings-${section.id}`)
    ).filter((element): element is HTMLElement => element !== null);
    if (elements.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
        const id = visible[0]?.target.id;
        if (id) setActiveSection(id.replace('trigger-settings-', ''));
      },
      { rootMargin: '-20% 0px -60% 0px' }
    );
    elements.forEach((element) => observer.observe(element));
    return () => observer.disconnect();
  }, []);

  const togglePermission = (list: string[], permission: string): string[] =>
    list.includes(permission) ? list.filter((entry) => entry !== permission) : [...list, permission];

  const handleTagKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault();
      handleAddTag();
    }
  };

  const scrollTo = (id: string) => {
    document
      .getElementById(`trigger-settings-${id}`)
      ?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  const copyInviteLink = async (invitation: Invitation) => {
    await navigator.clipboard.writeText(`${window.location.origin}/#/invitations/${invitation.token}`);
    setCopiedToken(invitation.token);
    toast.success(t('settings.invitations.linkCopied'));
    setTimeout(() => setCopiedToken(null), 2000);
  };

  const handleGrantAccess = async () => {
    if (!accessAccountId.trim() || accessPermissions.length === 0) {
      toast.error(t('settings.access.selectAccount'));
      return;
    }
    try {
      await grantAccess.mutateAsync({
        triggerId,
        data: { account_id: accessAccountId.trim(), permissions: accessPermissions },
      });
      toast.success(t('settings.access.grantSuccess'));
      setAccessAccountId('');
      setAccessPermissions(DEFAULT_SHARING_PERMISSIONS);
    } catch {
      toast.error(t('settings.access.grantError'));
    }
  };

  const handleRevokeAccess = async () => {
    if (!accessToRevoke) return;
    try {
      await revokeAccess.mutateAsync({ triggerId, accessId: accessToRevoke.id });
      toast.success(t('settings.access.revokeSuccess'));
    } catch {
      toast.error(t('settings.access.revokeError'));
    } finally {
      setAccessToRevoke(null);
    }
  };

  // The grant endpoint upserts on (trigger, subject), so re-granting the same
  // account with the new permission set updates the existing row in place.
  const handleUpdateAccessPermissions = async (access: TriggerAccess, permission: string) => {
    const permissions = togglePermission(access.permissions, permission);
    if (permissions.length === 0) {
      toast.error(t('settings.access.minOnePermission'));
      return;
    }
    try {
      await grantAccess.mutateAsync({
        triggerId,
        data: { account_id: access.accountId, permissions },
      });
      toast.success(t('settings.access.updateSuccess'));
    } catch {
      toast.error(t('settings.access.updateError'));
    }
  };

  // Group changes apply immediately, outside the form's save bar. The API DTO
  // cannot tell an explicit JSON null from an absent field, so an empty string
  // is the wire format for "no group".
  const handleGroupChange = (groupId: string | null) => {
    updateTrigger.mutate({ id: triggerId, data: { group_id: groupId ?? '' } });
  };

  const handleCreateInvitation = async () => {
    if (invitationPermissions.length === 0) {
      toast.error(t('sharing.toast.selectPermission'));
      return;
    }
    try {
      const invitation = await createInvitation.mutateAsync({
        triggerId,
        data: { permissions: invitationPermissions, expires_in_hours: invitationExpiration },
      });
      setFreshInvitation(invitation);
      await copyInviteLink(invitation);
    } catch {
      toast.error(t('settings.invitations.createError'));
    }
  };

  const handleRevokeInvitation = async () => {
    if (!invitationToRevoke) return;
    try {
      await deleteInvitation.mutateAsync({ triggerId, invitationId: invitationToRevoke.id });
      toast.success(t('settings.invitations.revokeSuccess'));
      if (freshInvitation?.id === invitationToRevoke.id) setFreshInvitation(null);
    } catch {
      toast.error(t('settings.invitations.revokeError'));
    } finally {
      setInvitationToRevoke(null);
    }
  };

  const handleTransfer = async () => {
    if (!transferTargetId) return;
    try {
      await transferTrigger.mutateAsync({
        triggerId,
        data: { targetType: transferType, targetId: transferTargetId },
      });
      toast.success(t('settings.ownership.success'));
      setTransferTenantId('');
      setTransferAccountId('');
    } catch {
      toast.error(t('settings.ownership.error'));
    } finally {
      setConfirmTransfer(false);
      setTransferType('tenant');
    }
  };

  const handleDelete = async () => {
    try {
      await deleteTrigger.mutateAsync(triggerId);
      navigate('/dashboard');
    } catch {
      toast.error(t('settings.dangerZone.deleteError'));
    } finally {
      setConfirmDelete(false);
    }
  };

  return (
    <div className="flex flex-col gap-4">
      {/* Kept on purpose: the API has no per-field autosave for this form. Name,
          slug, description, tags, colour, public visibility, allow-public-events,
          quota, event mode and max batch size are all persisted by the single
          PATCH /triggers/:id issued from useEditTriggerViewModel. Group, access
          grants, invitations, ownership transfer and delete each have their own
          mutation and apply immediately. */}
      <div className="sticky top-0 z-10 -mx-1 flex flex-wrap items-center justify-between gap-2 border-b border-border bg-background/90 px-1 py-2.5 backdrop-blur-sm">
        <p className="text-xs text-text-secondary">{t('settings.saveHint')}</p>
        <div className="flex items-center gap-2">
          <Button variant="ghost" className="!px-3 !py-1.5 !text-sm" onClick={reset}>
            {t('settings.discard')}
          </Button>
          <Button
            variant="primary"
            className="!px-3 !py-1.5 !text-sm"
            onClick={() => void handleSubmit()}
            isLoading={isLoading}
            disabled={!canSubmit}
          >
            {t('settings.save')}
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-start gap-6">
        <nav
          aria-label={t('settings.sidebar.title')}
          className="sticky top-16 hidden w-44 shrink-0 flex-col gap-0.5 lg:flex"
        >
          {SECTIONS.filter((section) => canManageAccess || !OWNER_ONLY_SECTIONS.has(section.id)).map(
            (section) => {
              const Icon = section.icon;
              const active = section.id === activeSection;
              return (
                <button
                  key={section.id}
                  type="button"
                  aria-current={active ? 'true' : undefined}
                  onClick={() => {
                    setActiveSection(section.id);
                    scrollTo(section.id);
                  }}
                  className={`flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-sm font-medium outline-none transition-colors hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary ${
                    active
                      ? 'text-text-primary'
                      : 'text-text-secondary hover:text-text-primary'
                  }`}
                >
                  <Icon className="size-4" />
                  {t(section.labelKey)}
                </button>
              );
            }
          )}
        </nav>

        <div className="flex min-w-[300px] max-w-[720px] flex-1 flex-col gap-3.5">
          <div id="trigger-settings-general" className="scroll-mt-20">
            <SettingsSection title={t('settings.general.title')} description={t('settings.general.subtitle')}>
              <div className="flex flex-col gap-4">
                <label className="flex flex-col gap-1.5">
                  <span className="text-sm font-medium text-text-primary">{t('settings.name')}</span>
                  <input
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    placeholder={t('settings.namePlaceholder')}
                    className="rounded-md border border-border bg-background px-3 py-2 font-mono text-sm text-text-primary outline-none placeholder:text-text-secondary focus-visible:ring-2 focus-visible:ring-primary"
                  />
                </label>

                <div className="flex flex-col gap-1.5">
                  <span className="text-sm font-medium text-text-primary">
                    {t('settings.general.slug')}{' '}
                    <span className="font-normal text-text-secondary">{t('settings.general.slugHint')}</span>
                  </span>
                  <div
                    className={`flex items-center overflow-hidden rounded-md border bg-background ${
                      slugError ? 'border-error' : 'border-border'
                    }`}
                  >
                    <span className="whitespace-nowrap pl-3 font-mono text-xs text-text-secondary">
                      {t('settings.general.slugPrefix')}
                    </span>
                    <input
                      value={slug}
                      onChange={(event) => setSlug(event.target.value)}
                      aria-label={t('settings.general.slug')}
                      placeholder={t('settings.general.slugPlaceholder')}
                      spellCheck={false}
                      className="min-w-0 flex-1 bg-transparent py-2 pl-1 pr-3 font-mono text-sm text-text-primary outline-none placeholder:text-text-secondary"
                    />
                  </div>
                  {slugError && (
                    <p className="text-xs text-error">
                      {t('settings.general.slugError', {
                        min: SLUG_MIN_LENGTH,
                        max: SLUG_MAX_LENGTH,
                      })}
                    </p>
                  )}
                  <p className="flex flex-wrap items-center gap-2 text-xs">
                    <span className="font-mono text-text-secondary break-all">{publicUrl}</span>
                    <span className="text-text-secondary">{t('settings.general.publicUrlNote')}</span>
                  </p>
                </div>

                <label className="flex flex-col gap-1.5">
                  <span className="text-sm font-medium text-text-primary">
                    {t('settings.description')}{' '}
                    <span className="font-normal text-text-secondary">{t('settings.optional')}</span>
                  </span>
                  <input
                    value={description}
                    onChange={(event) => setDescription(event.target.value)}
                    placeholder={t('settings.descriptionPlaceholder')}
                    className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none placeholder:text-text-secondary focus-visible:ring-2 focus-visible:ring-primary"
                  />
                </label>

                <div className="flex flex-col gap-1.5">
                  <span className="text-sm font-medium text-text-primary">
                    {t('settings.tags')}{' '}
                    <span className="font-normal text-text-secondary">{t('settings.general.tagsHint')}</span>
                  </span>
                  <div className="flex flex-wrap items-center gap-1.5 rounded-md border border-border bg-background px-2 py-1.5">
                    {tags
                      .map((tag) => (
                        <span
                          key={tag}
                          className="inline-flex items-center gap-1 rounded-full border border-border bg-surface-elevated px-2 py-0.5 font-mono text-xs text-text-primary"
                        >
                          {tag}
                          <button
                            type="button"
                            onClick={() => handleRemoveTag(tag)}
                            aria-label={t('settings.general.removeTag', { tag })}
                            className="text-text-secondary outline-none hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
                          >
                            <X className="size-3.5" />
                          </button>
                        </span>
                      ))}
                    <input
                      value={tagInput}
                      onChange={(event) => setTagInput(event.target.value)}
                      onKeyDown={handleTagKeyDown}
                      onBlur={handleAddTag}
                      aria-label={t('settings.tags')}
                      placeholder={t('settings.tagsPlaceholder')}
                      className="min-w-[120px] flex-1 bg-transparent px-1 py-1 text-sm text-text-primary outline-none placeholder:text-text-secondary"
                    />
                  </div>
                </div>

                {eventMode !== 'click' ? (
                  <label className="flex flex-col gap-1.5">
                    <span className="text-sm font-medium text-text-primary">
                      {t('settings.general.maxBatchSize', {
                        min: maxBatchSizeMin,
                        max: maxBatchSizeMax,
                      })}
                    </span>
                    <input
                      type="number"
                      min={maxBatchSizeMin}
                      max={maxBatchSizeMax}
                      value={maxBatchSize}
                      onChange={(event) => setMaxBatchSize(event.target.value)}
                      placeholder={t('settings.eventMode.maxBatchSizePlaceholder')}
                      className={`w-40 rounded-md border bg-background px-3 py-2 font-mono text-sm text-text-primary outline-none focus-visible:ring-2 ${
                        isMaxBatchSizeValid
                          ? 'border-border focus-visible:ring-primary'
                          : 'border-error focus-visible:ring-error'
                      }`}
                    />
                    {!isMaxBatchSizeValid && (
                      <p className="text-xs text-error">
                        {t('settings.eventMode.maxBatchSizeError', {
                          min: maxBatchSizeMin,
                          max: maxBatchSizeMax,
                        })}
                      </p>
                    )}
                  </label>
                ) : (
                  <p className="text-xs text-text-secondary">{t('settings.eventMode.batchDisabled')}</p>
                )}

                <div className="flex flex-col gap-1.5">
                  <span id="trigger-settings-group-label" className="text-sm font-medium text-text-primary">
                    {t('groups.title')}
                  </span>
                  <div
                    role="radiogroup"
                    aria-labelledby="trigger-settings-group-label"
                    className="flex flex-wrap gap-1.5"
                  >
                    <button
                      type="button"
                      role="radio"
                      aria-checked={!trigger.groupId}
                      onClick={() => handleGroupChange(null)}
                      disabled={updateTrigger.isPending}
                      className={`rounded-full border px-2.5 py-1 text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-50 ${
                        !trigger.groupId
                          ? 'border-primary bg-primary/10 text-primary-text'
                          : 'border-border text-text-secondary hover:border-border-hover hover:text-text-primary'
                      }`}
                    >
                      {t('settings.groupNone')}
                    </button>
                    {groups.map((group) => (
                      <button
                        key={group.id}
                        type="button"
                        role="radio"
                        aria-checked={trigger.groupId === group.id}
                        onClick={() => handleGroupChange(group.id)}
                        disabled={updateTrigger.isPending}
                        className={`flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-50 ${
                          trigger.groupId === group.id
                            ? 'border-primary bg-primary/10 text-primary-text'
                            : 'border-border text-text-secondary hover:border-border-hover hover:text-text-primary'
                        }`}
                      >
                        <span
                          aria-hidden="true"
                          className="size-[7px] rounded-sm"
                          style={{ backgroundColor: resolveChartColor(group.color).cssVar }}
                        />
                        {group.name}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="flex flex-col gap-1.5">
                  <span className="text-sm font-medium text-text-primary">
                    {t('settings.color')}{' '}
                    <span className="font-normal text-text-secondary">{t('settings.colorHint')}</span>
                  </span>
                  <ColorPicker
                    colors={colorOptions}
                    value={color}
                    onChange={setColor}
                  />
                </div>
              </div>
            </SettingsSection>
          </div>

          <div id="trigger-settings-visibility" className="flex scroll-mt-20 flex-col gap-3.5">
            <SettingsSection title={t('settings.visibility.title')} description={t('settings.visibility.subtitle')}>
              <div className="flex flex-col gap-3.5">
                <div className="flex flex-wrap items-center gap-3">
                  <div className="min-w-[200px] flex-1">
                    <p className="text-sm font-medium text-text-primary">{t('settings.visibility.owner')}</p>
                    <p className="text-xs text-text-secondary">{t('settings.visibility.ownerNote')}</p>
                  </div>
                  <TriggerOwnerBadge trigger={trigger} />
                  {canManageAccess && (
                    <button
                      type="button"
                      onClick={() => {
                        setActiveSection('ownership');
                        scrollTo('ownership');
                      }}
                      className="rounded-sm text-xs text-primary-text outline-none transition-colors hover:underline focus-visible:ring-2 focus-visible:ring-primary"
                    >
                      {t('settings.visibility.changeOwnership')}
                    </button>
                  )}
                </div>

                {(publicTriggersEnabled || trigger.visibility === 'public') && (
                  <div className="h-px bg-border" />
                )}

                {publicTriggersEnabled ? (
                  <div className="flex flex-col gap-1.5">
                    <p className="text-sm font-medium text-text-primary">
                      {t('settings.visibility.level')}
                    </p>
                    <TriggerVisibilitySelector
                      value={isPublic ? 'public' : 'private'}
                      onChange={(value) => setIsPublic(value === 'public')}
                      keyPrefix="settings.visibility"
                    />
                  </div>
                ) : (
                  trigger.visibility === 'public' && (
                    <div className="flex flex-col gap-2">
                      <p className="text-xs text-text-secondary">
                        {t('settings.visibility.disabledPublicNote')}
                      </p>
                      {isPublic ? (
                        <div>
                          <Button
                            variant="ghost"
                            className="!px-3 !py-1.5 !text-sm"
                            onClick={() => setIsPublic(false)}
                          >
                            {t('settings.visibility.makePrivate')}
                          </Button>
                        </div>
                      ) : (
                        <p className="text-xs font-medium text-text-primary">
                          {t('settings.visibility.makePrivateDone')}
                        </p>
                      )}
                    </div>
                  )
                )}
              </div>
            </SettingsSection>

            {publicTriggersEnabled && (
              <div className="flex items-center gap-3 rounded-lg border border-border bg-surface p-4">
                <div className="flex-1">
                  <p className="text-sm font-medium text-text-primary">
                    {t('settings.visibility.allowPublicEvents')}
                  </p>
                  <p className="text-xs text-text-secondary">
                    {isPublic
                      ? t('settings.visibility.allowPublicEventsDesc')
                      : t('settings.visibility.allowPublicEventsPrivateHint')}
                  </p>
                </div>
                <Toggle
                  checked={allowPublicEvents}
                  onChange={setAllowPublicEvents}
                  disabled={!isPublic}
                />
              </div>
            )}

            {publicTriggersEnabled && allowPublicEvents && plansEnabled && (
              <div className="flex flex-col gap-3.5 rounded-lg border border-border bg-surface p-4">
                <div>
                  <p className="text-sm font-medium text-text-primary">
                    {t('settings.quota.title')}
                  </p>
                  <p className="text-xs text-text-secondary">{t('settings.quota.description')}</p>
                </div>
                <div className="grid gap-4 sm:grid-cols-2">
                  <QuotaRow
                    label={t('settings.quota.hourly')}
                    field="hourly_limit"
                    current={trigger.publicQuota?.current_hourly ?? 0}
                    limit={hourlyLimit}
                    onChange={setHourlyLimit}
                  />
                  <QuotaRow
                    label={t('settings.quota.daily')}
                    field="daily_limit"
                    current={trigger.publicQuota?.current_daily ?? 0}
                    limit={dailyLimit}
                    onChange={setDailyLimit}
                  />
                </div>
              </div>
            )}
          </div>

          <div id="trigger-settings-event-mode" className="scroll-mt-20">
            <SettingsSection title={t('settings.eventMode.title')} description={t('settings.eventMode.subtitle')}>
              <div className="flex flex-col gap-3">
                <div
                  role="radiogroup"
                  aria-label={t('settings.eventMode.title')}
                  className="flex gap-0.5 rounded-md border border-border bg-background p-0.5"
                >
                  {eventModes.map((mode) => (
                    <button
                      key={mode.value}
                      type="button"
                      role="radio"
                      aria-checked={eventMode === mode.value}
                      onClick={() => setEventMode(mode.value)}
                      className={`min-h-6 flex-1 rounded-sm px-2 py-1 text-center text-sm font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
                        eventMode === mode.value
                          ? 'bg-primary text-primary-fg'
                          : 'text-text-secondary hover:text-text-primary'
                      }`}
                    >
                      {t(`create.eventMode.${mode.value}`)}
                    </button>
                  ))}
                </div>
                <p className="text-xs text-text-secondary">{t('settings.eventMode.description')}</p>
              </div>
            </SettingsSection>
          </div>

          {canManageAccess && (
          <div id="trigger-settings-access" className="scroll-mt-20">
            <SettingsSection title={t('settings.access.title')} description={t('settings.access.description')}>
              <div className="flex flex-col gap-4">
                <div className="flex flex-wrap items-center gap-2">
                  {showCandidateSelect ? (
                    <Select
                      value={accessAccountId}
                      onChange={setAccessAccountId}
                      options={[
                        { value: '', label: t('settings.access.accountPlaceholder') },
                        ...grantCandidates.map((candidate) => ({
                          value: candidate.accountId,
                          label: candidate.tenantName
                            ? `${candidate.accountId} · ${candidate.tenantName}`
                            : candidate.accountId,
                        })),
                      ]}
                      aria-label={t('settings.access.accountId')}
                      className="min-w-[180px] flex-1"
                    />
                  ) : (
                    <input
                      value={accessAccountId}
                      onChange={(event) => setAccessAccountId(event.target.value)}
                      aria-label={t('settings.access.accountId')}
                      placeholder={t('settings.access.accountId')}
                      className="min-w-[180px] flex-1 rounded-md border border-border bg-background px-3 py-2 font-mono text-sm text-text-primary outline-none placeholder:text-text-secondary focus-visible:ring-2 focus-visible:ring-primary"
                    />
                  )}
                  {grantCandidates.length > 0 && (
                    <button
                      type="button"
                      onClick={() => {
                        setManualAccountEntry((current) => !current);
                        setAccessAccountId('');
                      }}
                      className="rounded-sm text-xs text-primary-text outline-none transition-colors hover:underline focus-visible:ring-2 focus-visible:ring-primary"
                    >
                      {manualAccountEntry
                        ? t('settings.access.useList')
                        : t('settings.access.useManual')}
                    </button>
                  )}
                  <PermissionChips
                    selected={accessPermissions}
                    onToggle={(permission) =>
                      setAccessPermissions((current) => togglePermission(current, permission))
                    }
                  />
                  <Button
                    variant="outline"
                    onClick={() => void handleGrantAccess()}
                    isLoading={grantAccess.isPending}
                    disabled={!accessAccountId.trim() || accessPermissions.length === 0}
                  >
                    {t('settings.access.grant')}
                  </Button>
                </div>

                {isAccessLoading ? (
                  <p className="text-sm text-text-secondary">{t('settings.access.loading')}</p>
                ) : accessList.length === 0 ? (
                  <p className="text-sm text-text-secondary">{t('settings.access.empty')}</p>
                ) : (
                  <ul className="flex flex-col">
                    {accessList.map((access) => (
                      <li
                        key={access.id}
                        className="flex flex-wrap items-center gap-2.5 border-t border-border pt-2.5"
                      >
                        <span className="flex size-7 flex-none items-center justify-center rounded-full border border-border bg-surface-elevated font-mono text-[10px] font-semibold text-text-secondary">
                          {access.accountId.slice(0, 2).toUpperCase()}
                        </span>
                        <div className="min-w-[160px] flex-1">
                          <div className="truncate font-mono text-xs font-medium text-text-primary">
                            {access.accountId.slice(0, 8)}
                          </div>
                          <div className="break-all font-mono text-[11px] text-text-secondary">
                            {t('settings.access.accountIdLabel', { id: access.accountId })}
                          </div>
                        </div>
                        <PermissionChips
                          selected={access.permissions}
                          onToggle={(permission) =>
                            void handleUpdateAccessPermissions(access, permission)
                          }
                        />
                        <span className="rounded-full border border-border px-2 py-px text-[11px] font-semibold text-success">
                          {t('settings.access.active')}
                        </span>
                        <span className="min-w-[84px] text-xs text-text-secondary">
                          {formatDate(access.grantedAt)}
                        </span>
                        <button
                          type="button"
                          onClick={() => setAccessToRevoke(access)}
                          title={t('settings.access.revoke')}
                          aria-label={t('settings.access.revoke')}
                          className="rounded p-1 text-text-secondary outline-none transition-colors hover:text-error focus-visible:ring-2 focus-visible:ring-primary"
                        >
                          <X className="size-4" />
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </SettingsSection>
          </div>
          )}

          {canManageAccess && (
          <div id="trigger-settings-invitations" className="scroll-mt-20">
            <SettingsSection
              title={t('settings.invitations.title')}
              description={t('settings.invitations.description')}
            >
              <div className="flex flex-col gap-4">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm text-text-secondary">
                    {t('settings.invitations.grants')}
                  </span>
                  <PermissionChips
                    selected={invitationPermissions}
                    onToggle={(permission) =>
                      setInvitationPermissions((current) => togglePermission(current, permission))
                    }
                  />
                  <div className="flex-1" />
                  <Select
                    value={String(invitationExpiration)}
                    onChange={(value) => setInvitationExpiration(Number(value))}
                    options={EXPIRATION_OPTIONS.map((option) => ({
                      value: String(option.hours),
                      label: t(option.labelKey),
                    }))}
                    aria-label={t('settings.invitations.expirationLabel')}
                  />
                  <Button
                    variant="primary"
                    icon={<Link2 className="size-4" />}
                    onClick={() => void handleCreateInvitation()}
                    isLoading={createInvitation.isPending}
                    disabled={invitationPermissions.length === 0}
                  >
                    {t('settings.invitations.create')}
                  </Button>
                </div>

                {freshInvitation && (
                  <div className="flex flex-col gap-2 rounded-md border border-primary bg-background p-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <Link2 className="size-4 text-primary-text" />
                      <span className="flex-1 text-sm font-semibold text-text-primary">
                        {t('settings.invitations.created')}
                      </span>
                      <span className="text-xs text-text-secondary">
                        {t('settings.invitations.expiresAt', {
                          date: formatDate(freshInvitation.expiresAt),
                        })}
                      </span>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="min-w-0 flex-1 break-all font-mono text-xs text-text-primary">
                        {`${window.location.origin}/#/invitations/${freshInvitation.token}`}
                      </span>
                      <Button
                        variant="outline"
                        className="!px-2.5 !py-1 !text-xs"
                        icon={
                          copiedToken === freshInvitation.token ? (
                            <Check className="size-3.5" />
                          ) : (
                            <Copy className="size-3.5" />
                          )
                        }
                        onClick={() => void copyInviteLink(freshInvitation)}
                      >
                        {copiedToken === freshInvitation.token
                          ? t('settings.invitations.copied')
                          : t('settings.invitations.copy')}
                      </Button>
                    </div>
                    <p className="text-xs text-text-secondary">{t('settings.invitations.shareNote')}</p>
                  </div>
                )}

                {isInvitationsLoading ? (
                  <p className="text-sm text-text-secondary">{t('settings.invitations.loading')}</p>
                ) : invitations.length === 0 ? (
                  <p className="text-sm text-text-secondary">{t('settings.invitations.empty')}</p>
                ) : (
                  <ul className="flex flex-col">
                    {invitations.map((invitation) => {
                      const status = invitationStatus(invitation);
                      return (
                        <li
                          key={invitation.id}
                          className={`flex flex-wrap items-center gap-2 border-t border-border py-2.5 first:border-t-0 ${
                            status === 'active' ? '' : 'opacity-60'
                          }`}
                        >
                          <Link2 className="size-4 shrink-0 text-text-secondary" />
                          <span className="min-w-[160px] flex-1 truncate font-mono text-xs text-text-primary">
                            {invitation.token.slice(0, 16)}…
                          </span>
                          <span className="flex flex-wrap gap-1">
                            {invitation.permissions.map((permission) => (
                              <Badge key={permission} variant="neutral">
                                {t(`permissions.${permission}.label`)}
                              </Badge>
                            ))}
                          </span>
                          <Badge
                            variant={
                              status === 'active' ? 'success' : status === 'used' ? 'neutral' : 'error'
                            }
                          >
                            {t(`settings.invitations.status.${status}`)}
                          </Badge>
                          <span className="text-xs text-text-secondary">
                            {formatDate(invitation.expiresAt)}
                          </span>
                          <button
                            type="button"
                            onClick={() => void copyInviteLink(invitation)}
                            title={t('settings.invitations.copy')}
                            aria-label={t('settings.invitations.copy')}
                            className="rounded p-1 text-text-secondary outline-none transition-colors hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
                          >
                            {copiedToken === invitation.token ? (
                              <Check className="size-4 text-success" />
                            ) : (
                              <Copy className="size-4" />
                            )}
                          </button>
                          <button
                            type="button"
                            onClick={() => setInvitationToRevoke(invitation)}
                            title={t('settings.invitations.revoke')}
                            aria-label={t('settings.invitations.revoke')}
                            className="rounded p-1 text-text-secondary outline-none transition-colors hover:text-error focus-visible:ring-2 focus-visible:ring-primary"
                          >
                            <Trash2 className="size-4" />
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                )}
              </div>
            </SettingsSection>
          </div>
          )}

          {canManageAccess && (
          <div id="trigger-settings-ownership" className="scroll-mt-20">
            <SettingsSection
              title={t('settings.ownership.title')}
              description={t('settings.ownership.description')}
            >
              <div className="flex flex-col gap-4">
                <div className="flex flex-wrap items-center gap-3">
                  <span className="text-sm text-text-secondary">
                    {t('settings.ownership.currentOwner')}
                  </span>
                  <TriggerOwnerBadge trigger={trigger} />
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm text-text-secondary">
                    {t('settings.ownership.transferTo')}
                  </span>
                  <div
                    role="radiogroup"
                    aria-label={t('settings.ownership.transferTo')}
                    className="flex gap-0.5 rounded-md border border-border bg-background p-0.5"
                  >
                    {(['tenant', 'account'] as const).map((type) => (
                      <button
                        key={type}
                        type="button"
                        role="radio"
                        aria-checked={transferType === type}
                        onClick={() => setTransferType(type)}
                        className={`rounded-sm px-2.5 py-1 text-sm font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
                          transferType === type
                            ? 'bg-primary text-primary-fg'
                            : 'text-text-secondary hover:text-text-primary'
                        }`}
                      >
                        {t(`settings.ownership.targetType.${type}`)}
                      </button>
                    ))}
                  </div>

                  {transferType === 'tenant' ? (
                    <Select
                      value={transferTenantId}
                      onChange={setTransferTenantId}
                      options={[
                        { value: '', label: t('settings.ownership.selectTenant') },
                        ...tenants.map((tenant) => ({ value: tenant.id, label: tenant.name })),
                      ]}
                      aria-label={t('settings.ownership.selectTenant')}
                      className="min-w-[180px]"
                    />
                  ) : (
                    <input
                      value={transferAccountId}
                      onChange={(event) => setTransferAccountId(event.target.value)}
                      aria-label={t('settings.ownership.accountId')}
                      placeholder={t('settings.ownership.accountId')}
                      className="min-w-[180px] flex-1 rounded-md border border-border bg-background px-3 py-2 font-mono text-sm text-text-primary outline-none placeholder:text-text-secondary focus-visible:ring-2 focus-visible:ring-primary"
                    />
                  )}

                  <Button
                    variant="outline"
                    icon={<ArrowRightLeft className="size-4" />}
                    onClick={() => setConfirmTransfer(true)}
                    disabled={!transferTargetId}
                  >
                    {t('settings.ownership.transfer')}
                  </Button>
                </div>

                {confirmTransfer && (
                  <div
                    ref={transferConfirmRef}
                    role="alert"
                    aria-live="assertive"
                    tabIndex={-1}
                    className="flex flex-wrap items-center gap-3 rounded-lg border border-warning p-3 outline-none"
                  >
                    <AlertTriangle className="size-4 shrink-0 text-warning" aria-hidden="true" />
                    <p className="min-w-[220px] flex-1 text-sm text-text-primary">
                      {t('settings.ownership.confirmMessage', {
                        name: trigger.name,
                        target: transferTargetLabel,
                      })}
                    </p>
                    <Button variant="outline" size="sm" onClick={() => setConfirmTransfer(false)}>
                      {t('settings.cancel')}
                    </Button>
                    <Button
                      variant="destructive"
                      size="sm"
                      onClick={() => void handleTransfer()}
                      isLoading={transferTrigger.isPending}
                    >
                      {t('settings.ownership.confirm')}
                    </Button>
                  </div>
                )}
              </div>
            </SettingsSection>
          </div>
          )}

          {canManageAccess && (
          <div id="trigger-settings-danger-zone" className="scroll-mt-20">
            <h2 className="mb-3 px-1 text-xs font-medium uppercase tracking-widest text-text-secondary">
              {t('settings.dangerZone.title')}
            </h2>
            <div className="flex flex-wrap items-center gap-3 rounded-lg border border-error bg-surface p-4">
              <p className="min-w-[200px] flex-1 text-sm text-error">
                {t('settings.dangerZone.subtitle')}
              </p>
              <Button
                variant="ghost"
                className="!border !border-error !bg-transparent !text-error hover:!bg-transparent"
                icon={<Trash2 className="size-4" />}
                onClick={() => setConfirmDelete(true)}
              >
                {t('settings.dangerZone.deleteButton')}
              </Button>
            </div>
          </div>
          )}
        </div>
      </div>

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t('settings.dangerZone.deleteConfirmTitle')}
        consequence={t('settings.dangerZone.deleteConfirmMessage')}
        confirmLabel={t('settings.dangerZone.deleteConfirmButton')}
        cancelLabel={t('settings.dangerZone.deleteCancelButton')}
        onConfirm={() => void handleDelete()}
        isLoading={deleteTrigger.isPending}
      />

      <ConfirmDialog
        open={accessToRevoke !== null}
        onOpenChange={(open) => {
          if (!open) setAccessToRevoke(null);
        }}
        title={t('settings.access.revokeTitle')}
        consequence={t('settings.access.revokeMessage', {
          account: accessToRevoke?.accountId.slice(0, 8) ?? '',
        })}
        confirmLabel={t('settings.access.revoke')}
        onConfirm={() => void handleRevokeAccess()}
        isLoading={revokeAccess.isPending}
      />

      <ConfirmDialog
        open={invitationToRevoke !== null}
        onOpenChange={(open) => {
          if (!open) setInvitationToRevoke(null);
        }}
        title={t('settings.invitations.revokeTitle')}
        consequence={t('settings.invitations.revokeMessage')}
        confirmLabel={t('settings.invitations.revoke')}
        onConfirm={() => void handleRevokeInvitation()}
        isLoading={deleteInvitation.isPending}
      />
    </div>
  );
};
