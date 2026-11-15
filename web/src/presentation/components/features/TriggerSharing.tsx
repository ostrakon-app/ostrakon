import { Copy, Trash2, X, UserMinus } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { Invitation } from '../../../domain/entities/Invitation';
import { TriggerAccess } from '../../../domain/entities/TriggerAccess';
import { SHARING_PERMISSIONS, DEFAULT_SHARING_PERMISSIONS } from '../../../shared/constants/permissions';
import { useInvitations, useCreateInvitation, useDeleteInvitation } from '../../hooks/useInvitations';
import { useTriggerAccess, useRevokeAccess } from '../../hooks/useTriggerAccess';
import { Button } from '../ui/Button';

interface TriggerSharingProps {
  triggerId: string;
}

const EXPIRATION_OPTIONS = [
  { value: 1, labelKey: '1hour' },
  { value: 24, labelKey: '24hours' },
  { value: 72, labelKey: '3days' },
  { value: 168, labelKey: '7days' },
];

export const TriggerSharing: React.FC<TriggerSharingProps> = ({ triggerId }) => {
  const { t } = useTranslation('triggers');
  const { data: invitations, isLoading: isLoadingInvitations } = useInvitations(triggerId);
  const { data: accessList, isLoading: isLoadingAccess } = useTriggerAccess(triggerId);
  const createInvitation = useCreateInvitation();
  const deleteInvitation = useDeleteInvitation();
  const revokeAccess = useRevokeAccess();
  const { format: formatDate } = useDateFormatter();

  const [showCreateModal, setShowCreateModal] = useState(false);
  const [selectedPermissions, setSelectedPermissions] = useState<string[]>(DEFAULT_SHARING_PERMISSIONS);
  const [expirationHours, setExpirationHours] = useState(24);

  const handleCreateInvitation = async () => {
    if (selectedPermissions.length === 0) {
      toast.error(t('sharing.toast.selectPermission'));
      return;
    }

    try {
      const result = await createInvitation.mutateAsync({
        triggerId,
        data: {
          permissions: selectedPermissions,
          expires_in_hours: expirationHours,
        },
      });

      // Copy the invitation link to clipboard
      const inviteUrl = `${window.location.origin}/#/invitations/${result.token}`;
      await navigator.clipboard.writeText(inviteUrl);
      toast.success(t('sharing.toast.invitationCreated'));
      setShowCreateModal(false);
      setSelectedPermissions(['read']);
    } catch {
      toast.error(t('sharing.toast.invitationFailed'));
    }
  };

  const handleDeleteInvitation = async (invitation: Invitation) => {
    try {
      await deleteInvitation.mutateAsync({
        triggerId,
        invitationId: invitation.id,
      });
      toast.success(t('sharing.toast.invitationRevoked'));
    } catch {
      toast.error(t('sharing.toast.revokeFailed'));
    }
  };

  const handleRevokeAccess = async (access: TriggerAccess) => {
    try {
      await revokeAccess.mutateAsync({
        triggerId,
        accessId: access.id,
      });
      toast.success(t('sharing.toast.accessRevoked'));
    } catch {
      toast.error(t('sharing.toast.accessRevokeFailed'));
    }
  };

  const handleCopyInviteLink = async (invitation: Invitation) => {
    const inviteUrl = `${window.location.origin}/#/invitations/${invitation.token}`;
    await navigator.clipboard.writeText(inviteUrl);
    toast.success(t('sharing.toast.linkCopied'));
  };

  const handlePermissionToggle = (permission: string) => {
    setSelectedPermissions((prev) =>
      prev.includes(permission)
        ? prev.filter((p) => p !== permission)
        : [...prev, permission]
    );
  };

  const formatPermissions = (permissions: string[]) => {
    return permissions.join(', ');
  };

  const activeInvitations = invitations?.filter((i) => !i.used && new Date(i.expiresAt) > new Date()) || [];
  const usedInvitations = invitations?.filter((i) => i.used) || [];

  return (
    <>
      <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary mb-3 px-1">
        {t('sharing.title')}
      </h2>

      <div className="rounded-lg border border-border bg-surface p-4 space-y-4">
        {/* Create Invitation Button */}
        <Button
          variant="secondary"
          onClick={() => setShowCreateModal(true)}
          className="w-full"
        >
          {t('sharing.createButton')}
        </Button>

        {/* Active Invitations */}
        {activeInvitations.length > 0 && (
          <div>
            <p className="text-text-secondary text-xs font-medium mb-2">{t('sharing.activeInvitations')}</p>
            <div className="space-y-2">
              {activeInvitations.map((invitation) => (
                <div
                  key={invitation.id}
                  className="flex items-center justify-between p-3 bg-surface-hover rounded-md"
                >
                  <div className="flex-1 min-w-0">
                    <p className="text-text-primary text-sm font-medium truncate">
                      {formatPermissions(invitation.permissions)}
                    </p>
                    <p className="text-text-muted text-xs">
                      {t('sharing.expires')} {formatDate(invitation.expiresAt)}
                    </p>
                  </div>
                  <div className="flex gap-2">
                    <button
                      onClick={() => handleCopyInviteLink(invitation)}
                      className="p-2 text-text-secondary hover:text-text-primary rounded-sm hover:bg-surface-hover"
                    >
                      <Copy className="w-4 h-4" />
                    </button>
                    <button
                      onClick={() => handleDeleteInvitation(invitation)}
                      className="p-2 text-error hover:text-error/80 rounded-sm hover:bg-error/10"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Members with Access */}
        {isLoadingAccess ? (
          <p className="text-text-muted text-sm">{t('sharing.loadingAccess')}</p>
        ) : accessList && accessList.length > 0 ? (
          <div>
            <p className="text-text-secondary text-xs font-medium mb-2">{t('sharing.membersWithAccess')}</p>
            <div className="space-y-2">
              {accessList.map((access) => (
                <div
                  key={access.id}
                  className="flex items-center justify-between p-3 bg-surface-hover rounded-md"
                >
                  <div className="flex-1 min-w-0">
                    <p className="text-text-primary text-sm font-medium truncate">
                      {access.accountId.slice(0, 8)}...
                    </p>
                    <p className="text-text-muted text-xs">
                      {formatPermissions(access.permissions)} • {t('sharing.added')} {formatDate(access.grantedAt)}
                    </p>
                  </div>
                  <button
                    onClick={() => handleRevokeAccess(access)}
                    className="p-2 text-error hover:text-error/80 rounded-sm hover:bg-error/10"
                  >
                    <UserMinus className="w-4 h-4" />
                  </button>
                </div>
              ))}
            </div>
          </div>
        ) : (
          <p className="text-text-muted text-sm text-center py-2">
            {t('sharing.noAccess')}
          </p>
        )}

        {/* Used Invitations (collapsed) */}
        {usedInvitations.length > 0 && (
          <details className="group">
            <summary className="text-text-muted text-xs cursor-pointer hover:text-text-secondary">
              {t('sharing.usedInvitations', { count: usedInvitations.length })}
            </summary>
            <div className="mt-2 space-y-2">
              {usedInvitations.map((invitation) => (
                <div
                  key={invitation.id}
                  className="flex items-center justify-between p-2 bg-surface-hover rounded-md opacity-50"
                >
                  <div>
                    <p className="text-text-secondary text-xs">
                      {t('sharing.usedBy')} {invitation.usedBy?.slice(0, 8)}...
                    </p>
                    <p className="text-text-muted text-xs">
                      {invitation.usedAt && formatDate(invitation.usedAt)}
                    </p>
                  </div>
                </div>
              ))}
            </div>
          </details>
        )}

        {isLoadingInvitations && (
          <p className="text-text-muted text-sm text-center">{t('sharing.loadingInvitations')}</p>
        )}
      </div>

      {/* Create Invitation Modal */}
      {showCreateModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-background/80 backdrop-blur-sm p-4">
          <div className="w-full max-w-md bg-surface-elevated rounded-xl border border-border-strong">
            {/* Header */}
            <div className="flex items-center justify-between p-4 border-b border-border">
              <h3 className="text-text-primary text-lg font-bold">{t('sharing.modal.title')}</h3>
              <button
                onClick={() => setShowCreateModal(false)}
                className="p-2 text-text-secondary hover:text-text-primary rounded-sm hover:bg-surface-hover"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            {/* Content */}
            <div className="p-4 space-y-4">
              {/* Permissions */}
              <div>
                <p className="text-text-secondary text-sm font-medium mb-2">{t('sharing.modal.permissions')}</p>
                <div className="space-y-2">
                  {SHARING_PERMISSIONS.map(({ key, labelKey, descriptionKey, isDangerous }) => (
                    <label
                      key={key}
                      className="flex items-start gap-3 p-3 bg-surface-hover rounded-md cursor-pointer hover:bg-surface-hover/80"
                    >
                      <input
                        type="checkbox"
                        checked={selectedPermissions.includes(key)}
                        onChange={() => handlePermissionToggle(key)}
                        className="rounded border-border bg-surface text-primary focus:ring-primary h-4 w-4 mt-0.5"
                      />
                      <div>
                        <p className={`text-sm font-medium ${isDangerous ? 'text-warning' : 'text-text-primary'}`}>
                          {t(labelKey)}
                          {isDangerous && <span className="ml-1 text-xs">{t('sharing.modal.elevated')}</span>}
                        </p>
                        <p className="text-text-muted text-xs">{t(descriptionKey)}</p>
                      </div>
                    </label>
                  ))}
                </div>
                {selectedPermissions.some(p => SHARING_PERMISSIONS.find(opt => opt.key === p)?.isDangerous) && (
                  <div className="bg-warning/10 border border-warning/20 rounded-md p-3 mt-3">
                    <p className="text-warning text-xs">
                      <span className="font-bold">{t('sharing.modal.warning')}</span> {t('sharing.modal.warningMessage')}
                    </p>
                  </div>
                )}
              </div>

              {/* Expiration */}
              <div>
                <p className="text-text-secondary text-sm font-medium mb-2">{t('sharing.modal.expiresIn')}</p>
                <div className="flex gap-2">
                  {EXPIRATION_OPTIONS.map(({ value, labelKey }) => (
                    <button
                      key={value}
                      type="button"
                      onClick={() => setExpirationHours(value)}
                      className={`flex-1 py-2 px-3 rounded-md text-xs font-medium transition-colors ${
                        expirationHours === value
                          ? 'bg-primary text-text-primary'
                          : 'bg-surface-hover text-text-secondary hover:bg-surface-hover/80'
                      }`}
                    >
                      {t(`sharing.expiration.${labelKey}`)}
                    </button>
                  ))}
                </div>
              </div>
            </div>

            {/* Footer */}
            <div className="flex gap-3 p-4 border-t border-border">
              <Button variant="ghost" onClick={() => setShowCreateModal(false)} className="flex-1">
                {t('sharing.modal.cancel')}
              </Button>
              <Button
                variant="primary"
                onClick={handleCreateInvitation}
                isLoading={createInvitation.isPending}
                disabled={selectedPermissions.length === 0}
                className="flex-1"
              >
                {t('sharing.modal.createAndCopy')}
              </Button>
            </div>
          </div>
        </div>
      )}
    </>
  );
};
