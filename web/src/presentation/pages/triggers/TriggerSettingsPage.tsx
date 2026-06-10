import { ChevronLeft, Zap, X, Settings, Code, Share2, Eye, Sliders, AlertTriangle } from "lucide-react";
import React, { useRef, useState, useEffect } from "react";
import { useTranslation } from "react-i18next";
import { useParams, Navigate, useNavigate } from "react-router-dom";
import { toast } from "sonner";
import { IntegrationGuide } from "../../components/features/IntegrationGuide";
import { TriggerGroupSelector } from "../../components/features/TriggerGroupSelector";
import { TriggerSharing } from "../../components/features/TriggerSharing";
import { Button } from "../../components/ui/Button";
import { Collapsible } from "../../components/ui/Collapsible";
import { Toggle } from "../../components/ui/Toggle";
import { useConfirm } from "../../hooks/useConfirm";
import { useHasManagePermission } from "../../hooks/usePermissions";
import { useDeleteTrigger, useTrigger } from "../../hooks/useTriggers";
import { useEditTriggerViewModel } from "../../viewModels/useEditTriggerViewModel";

const NAV_ITEMS = [
  { id: 'general',     key: 'settings.nav.general',     icon: <Settings className="w-4 h-4" />,      danger: false },
  { id: 'visibility',  key: 'settings.nav.visibility',  icon: <Eye className="w-4 h-4" />,            danger: false },
  { id: 'event-mode',  key: 'settings.nav.eventMode',   icon: <Sliders className="w-4 h-4" />,        danger: false },
  { id: 'sharing',     key: 'settings.nav.sharing',     icon: <Share2 className="w-4 h-4" />,         danger: false },
  { id: 'integration', key: 'settings.nav.integration', icon: <Code className="w-4 h-4" />,           danger: false },
  { id: 'danger',      key: 'settings.nav.dangerZone',  icon: <AlertTriangle className="w-4 h-4" />,  danger: true  },
];

export const TriggerSettingsPage: React.FC = () => {
  const { t } = useTranslation("triggers");
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { hasManagePermission, isLoading: isPermissionLoading } =
    useHasManagePermission(id || "");
  const { confirm } = useConfirm();
  const deleteMutation = useDeleteTrigger();
  const { data: triggerData } = useTrigger(id || '', '24h');
  const mainRef = useRef<HTMLElement>(null);
  const [activeSection, setActiveSection] = useState<string>('general');

  const {
    name,
    setName,
    description,
    setDescription,
    color,
    setColor,
    tags,
    tagInput,
    setTagInput,
    availableColors,
    handleSubmit,
    handleCancel,
    handleAddTag,
    handleRemoveTag,
    isLoading,
    isFetching,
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
  } = useEditTriggerViewModel(id || "");

  // Track active section via IntersectionObserver
  useEffect(() => {
    const main = mainRef.current;
    if (!main) return;

    const observers: IntersectionObserver[] = [];
    const sectionVisibility: Record<string, number> = {};

    NAV_ITEMS.forEach(({ id: sectionId }) => {
      const el = main.querySelector(`#${sectionId}`);
      if (!el) return;

      const observer = new IntersectionObserver(
        ([entry]) => {
          sectionVisibility[sectionId] = entry.intersectionRatio;
          // Pick the section with the highest visibility ratio
          const best = Object.entries(sectionVisibility).sort((a, b) => b[1] - a[1])[0];
          if (best && best[1] > 0) setActiveSection(best[0]);
        },
        { root: main, threshold: [0, 0.25, 0.5, 0.75, 1] }
      );
      observer.observe(el);
      observers.push(observer);
    });

    return () => observers.forEach((o) => o.disconnect());
  }, [isFetching]);

  const handleTagKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      handleAddTag();
    }
  };

  const handleDelete = async () => {
    if (!id) return;
    const confirmed = await confirm({
      title: t("settings.dangerZone.deleteConfirmTitle"),
      message: t("settings.dangerZone.deleteConfirmMessage"),
      confirmText: t("settings.dangerZone.deleteConfirmButton"),
      cancelText: t("settings.dangerZone.deleteCancelButton"),
      variant: "danger",
    });
    if (!confirmed) return;
    try {
      await deleteMutation.mutateAsync(id);
      navigate("/dashboard");
    } catch {
      toast.error(t("settings.dangerZone.deleteError"));
    }
  };

  const scrollTo = (sectionId: string) => {
    const el = mainRef.current?.querySelector(`#${sectionId}`);
    el?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  if (!isPermissionLoading && !hasManagePermission) {
    return <Navigate to={`/trigger/${id}`} replace />;
  }

  if (isFetching || isPermissionLoading) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-text-primary" />
      </div>
    );
  }

  return (
    <div className="flex h-full overflow-hidden">

      {/* Sidebar — matches SettingsSidebar style */}
      <aside className="hidden md:flex flex-col w-64 shrink-0 border-r border-border overflow-y-auto">
        <div className="p-4 space-y-4">

          {/* Header */}
          <div className="px-3 py-2">
            <h2 className="text-lg font-bold text-text-primary">
              {t('settings.sidebar.title')}
            </h2>
            <p className="text-xs text-text-muted truncate">{name}</p>
          </div>

          {/* Back link */}
          <button
            onClick={handleCancel}
            className="flex items-center gap-2 px-3 py-2 w-full rounded-md text-sm text-text-secondary hover:text-text-primary hover:bg-surface-hover transition-colors"
          >
            <ChevronLeft className="w-4 h-4" />
            {t('settings.backToTrigger')}
          </button>

          {/* Nav items */}
          <div className="space-y-1">
            {NAV_ITEMS.map((item) => (
              <button
                key={item.id}
                onClick={() => scrollTo(item.id)}
                className={`w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm transition-colors ${
                  activeSection === item.id
                    ? item.danger
                      ? 'bg-error/10 text-error'
                      : 'bg-primary/20 text-primary'
                    : item.danger
                    ? 'text-error hover:text-error/80 hover:bg-error/10'
                    : 'text-text-secondary hover:text-text-primary hover:bg-surface-hover'
                }`}
              >
                {item.icon}
                {t(item.key)}
              </button>
            ))}
          </div>
        </div>
      </aside>

      {/* Content */}
      <main ref={mainRef} className="flex-1 overflow-y-auto min-h-0">

        {/* Sticky save bar */}
        <div className="sticky top-0 z-10 flex items-center justify-between px-6 py-3 border-b border-border bg-background/90 backdrop-blur-sm">
          <button
            onClick={handleCancel}
            className="md:hidden flex items-center gap-1 text-text-secondary hover:text-text-primary transition-colors"
          >
            <ChevronLeft className="w-4 h-4" />
          </button>
          <div className="flex items-center gap-2 ml-auto">
            <Button variant="ghost" className="!py-1.5 px-3 text-sm" onClick={handleCancel}>
              {t("settings.cancel")}
            </Button>
            <Button
              variant="primary"
              className="!py-1.5 px-3 text-sm"
              onClick={handleSubmit}
              isLoading={isLoading}
              disabled={!canSubmit}
            >
              {t("settings.save")}
            </Button>
          </div>
        </div>

        <div className="max-w-3xl mx-auto p-6 space-y-10">

          {/* General */}
          <section id="general" className="scroll-mt-16">
            <div className="mb-6">
              <h1 className="text-2xl font-bold text-text-primary font-display">
                {t("settings.general.title")}
              </h1>
              <p className="text-text-secondary text-sm mt-1">
                {t("settings.general.subtitle")}
              </p>
            </div>

            <div className="rounded-xl border border-border bg-surface p-5 space-y-4">
              <div className="flex items-start justify-between gap-3">
                <p className="text-text-muted text-xs uppercase tracking-wider font-medium font-sans">
                  {t("settings.general.title")}
                </p>
                <span
                  className="size-10 rounded-lg flex items-center justify-center text-text-primary shrink-0"
                  style={{ backgroundColor: color }}
                >
                  <Zap className="w-5 h-5" />
                </span>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <label className="flex flex-col gap-2">
                  <p className="text-text-secondary text-sm font-medium leading-normal font-sans">
                    {t("settings.name")}
                  </p>
                  <input
                    className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-secondary px-4 text-base"
                    placeholder={t("settings.namePlaceholder")}
                    autoFocus
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                  />
                </label>

                <label className="flex flex-col gap-2">
                  <p className="text-text-secondary text-sm font-medium leading-normal font-sans">
                    {t("settings.color")}
                  </p>
                  <div className="flex flex-wrap gap-3">
                    {availableColors.map((c) => (
                      <label key={c.hex} className="size-10 rounded-full cursor-pointer relative">
                        <input
                          className="peer sr-only"
                          name="color-identifier"
                          type="radio"
                          value={c.hex}
                          checked={color === c.hex}
                          onChange={() => setColor(c.hex)}
                        />
                        <div
                          className="absolute inset-0 rounded-full ring-2 ring-transparent ring-offset-2 ring-offset-surface peer-checked:ring-primary transition-all"
                          style={{ backgroundColor: c.hex }}
                        />
                      </label>
                    ))}
                  </div>
                </label>
              </div>

              <label className="flex flex-col gap-2">
                <p className="text-text-secondary text-sm font-medium leading-normal font-sans">
                  {t("settings.description")}
                </p>
                <input
                  className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-secondary px-4 text-base"
                  placeholder={t("settings.descriptionPlaceholder")}
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                />
              </label>

              <div className="space-y-2">
                <p className="text-text-secondary text-sm font-medium leading-normal font-sans">
                  {t("settings.tags")}
                </p>
                <div className="flex flex-wrap gap-2">
                  {tags
                    .filter((tag) => tag !== "public")
                    .map((tag) => (
                      <span
                        key={tag}
                        className="inline-flex items-center gap-1 px-2 py-1 bg-surface-hover text-text-primary text-xs rounded-full font-sans"
                      >
                        {tag}
                        <button type="button" onClick={() => handleRemoveTag(tag)} className="hover:text-text-primary">
                          <X className="w-4 h-4" />
                        </button>
                      </span>
                    ))}
                </div>
                <input
                  className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-10 placeholder:text-text-secondary px-4 text-sm font-sans"
                  placeholder={t("settings.tagsPlaceholder")}
                  value={tagInput}
                  onChange={(e) => setTagInput(e.target.value)}
                  onKeyDown={handleTagKeyDown}
                  onBlur={handleAddTag}
                />
              </div>

              {id && (
                <TriggerGroupSelector
                  triggerId={id}
                  currentGroupId={triggerData?.groupId}
                />
              )}
            </div>
          </section>

          {/* Visibility */}
          <section id="visibility" className="scroll-mt-16">
            <div className="mb-6">
              <h1 className="text-2xl font-bold text-text-primary font-display">
                {t("settings.visibility.title")}
              </h1>
              <p className="text-text-secondary text-sm mt-1">
                {t("settings.visibility.subtitle")}
              </p>
            </div>

            <div className="rounded-xl border border-border bg-surface p-5 space-y-4">
              <div className="space-y-4">
                <div className="flex items-center justify-between">
                  <div>
                    <p className="text-text-primary text-sm font-sans">{t("settings.visibility.makePublic")}</p>
                    <p className="text-text-secondary text-xs font-sans">{t("settings.visibility.makePublicDesc")}</p>
                  </div>
                  <Toggle checked={isPublic} onChange={setIsPublic} />
                </div>

                {isPublic && (
                  <div className="flex items-center justify-between">
                    <div>
                      <p className="text-text-primary text-sm font-sans">{t("settings.visibility.allowPublicEvents")}</p>
                      <p className="text-text-secondary text-xs font-sans">{t("settings.visibility.allowPublicEventsDesc")}</p>
                    </div>
                    <Toggle checked={allowPublicEvents} onChange={setAllowPublicEvents} />
                  </div>
                )}

                {allowPublicEvents && (
                  <Collapsible title={t("settings.rateLimits.title")}>
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                      <label className="flex flex-col">
                        <p className="text-text-secondary text-xs mb-1 font-sans">{t("settings.rateLimits.hourly")}</p>
                        <input
                          type="number" min="0" placeholder="e.g. 100"
                          value={hourlyLimit ?? ""}
                          onChange={(e) => setHourlyLimit(e.target.value ? parseInt(e.target.value, 10) : undefined)}
                          className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-10 placeholder:text-text-secondary px-4 text-sm"
                        />
                      </label>
                      <label className="flex flex-col">
                        <p className="text-text-secondary text-xs mb-1 font-sans">{t("settings.rateLimits.daily")}</p>
                        <input
                          type="number" min="0" placeholder="e.g. 1000"
                          value={dailyLimit ?? ""}
                          onChange={(e) => setDailyLimit(e.target.value ? parseInt(e.target.value, 10) : undefined)}
                          className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-10 placeholder:text-text-secondary px-4 text-sm"
                        />
                      </label>
                    </div>
                  </Collapsible>
                )}
              </div>
            </div>
          </section>

          {/* Event Mode */}
          <section id="event-mode" className="scroll-mt-16">
            <div className="mb-6">
              <h1 className="text-2xl font-bold text-text-primary font-display">
                {t("settings.eventMode.title")}
              </h1>
              <p className="text-text-secondary text-sm mt-1">
                {t("settings.eventMode.subtitle")}
              </p>
            </div>

            <div className="rounded-xl border border-border bg-surface p-5 space-y-4">
              <div className="flex flex-wrap gap-2">
                {eventModes.map((mode) => (
                  <button
                    key={mode.value}
                    type="button"
                    onClick={() => setEventMode(mode.value)}
                    className={`flex items-center gap-2 px-3 py-2 rounded-lg border transition-all font-sans text-sm ${
                      eventMode === mode.value
                        ? "border-primary bg-primary/10 text-primary"
                        : "border-border bg-background text-text-secondary hover:border-border-hover"
                    }`}
                  >
                    {mode.icon}
                    {t(`create.eventMode.${mode.value}`)}
                  </button>
                ))}
              </div>

              {eventMode !== "click" && (
                <label className="flex flex-col max-w-xs">
                  <p className="text-text-secondary text-xs mb-1 font-sans">
                    {t("settings.eventMode.maxBatchSize", { min: maxBatchSizeMin, max: maxBatchSizeMax })}
                  </p>
                  <input
                    type="number"
                    min={maxBatchSizeMin}
                    max={maxBatchSizeMax}
                    placeholder={t("settings.eventMode.maxBatchSizePlaceholder")}
                    value={maxBatchSize}
                    onChange={(e: React.ChangeEvent<HTMLInputElement>) => setMaxBatchSize(e.target.value)}
                    className={`flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 border bg-background h-10 placeholder:text-text-secondary px-4 text-sm ${
                      isMaxBatchSizeValid ? "border-border focus:ring-primary" : "border-error focus:ring-error"
                    }`}
                  />
                  {!isMaxBatchSizeValid && (
                    <p className="text-error text-xs mt-1 font-sans">
                      {t("settings.eventMode.maxBatchSizeError", { min: maxBatchSizeMin, max: maxBatchSizeMax })}
                    </p>
                  )}
                </label>
              )}
            </div>
          </section>

          {/* Sharing */}
          <section id="sharing" className="scroll-mt-16">
            <div className="mb-6">
              <h1 className="text-2xl font-bold text-text-primary font-display">
                {t("settings.sharing.title")}
              </h1>
              <p className="text-text-secondary text-sm mt-1">
                {t("settings.sharing.subtitle")}
              </p>
            </div>
            <TriggerSharing triggerId={id || ""} />
          </section>

          {/* Integration */}
          <section id="integration" className="scroll-mt-16">
            <div className="mb-6">
              <h1 className="text-2xl font-bold text-text-primary font-display">
                {t("settings.integration.title")}
              </h1>
              <p className="text-text-secondary text-sm mt-1">
                {t("settings.integration.subtitle")}
              </p>
            </div>
            <IntegrationGuide triggerId={id || ""} />
          </section>

          {/* Danger Zone */}
          <section id="danger" className="scroll-mt-16">
            <div className="mb-6">
              <h1 className="text-2xl font-bold text-error font-display">
                {t("settings.dangerZone.title")}
              </h1>
              <p className="text-text-secondary text-sm mt-1">
                {t("settings.dangerZone.subtitle")}
              </p>
            </div>
            <div className="rounded-xl border border-error/30 bg-error/5 p-5">
              <div className="flex items-center justify-end">
                <Button variant="danger" onClick={handleDelete} isLoading={deleteMutation.isPending}>
                  {t("settings.dangerZone.deleteButton")}
                </Button>
              </div>
            </div>
          </section>

        </div>
      </main>
    </div>
  );
};
