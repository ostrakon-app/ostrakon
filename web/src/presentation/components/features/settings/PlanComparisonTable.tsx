import { CheckCircle2, Info, ChevronDown } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';

interface PlanComparisonTableProps {
  currentPlan?: string;
}

interface PlanFeature {
  featureKey: string;
  free: string;
  premium: string;
  enterprise: string;
}

const PLAN_FEATURES: PlanFeature[] = [
  { featureKey: 'triggers', free: '5', premium: '100', enterprise: '500' },
  { featureKey: 'eventsMonth', free: '10,000', premium: '1,000,000', enterprise: '10,000,000' },
  { featureKey: 'dataRetention', free: '7d', premium: '1y', enterprise: '3y' },
  { featureKey: 'apiRateLimit', free: '600 rpm', premium: '12,000 rpm', enterprise: '60,000 rpm' },
  { featureKey: 'teamMembers', free: '1', premium: '10', enterprise: '50' },
];

const RPM_DETAILS: PlanFeature[] = [
  { featureKey: 'readGet', free: '120/min', premium: '6,000/min', enterprise: '30,000/min' },
  { featureKey: 'writePost', free: '60/min', premium: '3,000/min', enterprise: '15,000/min' },
  { featureKey: 'stats', free: '600/min', premium: '12,000/min', enterprise: '60,000/min' },
  { featureKey: 'eventIngestion', free: '300/min', premium: '10,000/min', enterprise: '50,000/min' },
];

const renderValue = (value: string) => {
  if (value === 'check') {
    return <CheckCircle2 className="w-5 h-5 text-success mx-auto" />;
  }
  if (value === '-') {
    return <span className="text-text-secondary">—</span>;
  }
  return <span>{value}</span>;
};

export const PlanComparisonTable: React.FC<PlanComparisonTableProps> = ({
  currentPlan = 'free',
}) => {
  const { t } = useTranslation('settings');
  const [showDetails, setShowDetails] = useState(false);

  const getHeaderClass = (plan: string) => {
    if (plan === currentPlan) {
      if (plan === 'premium') return 'text-success bg-success/10';
      return 'text-primary-text bg-primary/10';
    }
    return 'text-text-secondary';
  };

  const getCellHighlight = (plan: string) => {
    if (plan === currentPlan) {
      if (plan === 'premium') return 'bg-success/5';
      return 'bg-primary/5';
    }
    return '';
  };

  const currentLabel = t('plan.table.current');

  return (
    <div className="flex flex-col gap-4">
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-border">
              <th className="text-left py-3 px-2 text-text-secondary font-medium">{t('plan.table.feature')}</th>
              <th className={`text-center py-3 px-2 font-medium rounded-t-lg ${getHeaderClass('free')}`}>
{t('plan.planNames.free')}
                {currentPlan === 'free' && (
                  <span className="block text-xs font-normal mt-0.5">{currentLabel}</span>
                )}
              </th>
              <th className={`text-center py-3 px-2 font-medium rounded-t-lg ${getHeaderClass('premium')}`}>
{t('plan.planNames.premium')}
                {currentPlan === 'premium' && (
                  <span className="block text-xs font-normal mt-0.5">{currentLabel}</span>
                )}
              </th>
              <th className={`text-center py-3 px-2 font-medium rounded-t-lg ${getHeaderClass('enterprise')}`}>
{t('plan.planNames.enterprise')}
                {currentPlan === 'enterprise' && (
                  <span className="block text-xs font-normal mt-0.5">{currentLabel}</span>
                )}
              </th>
            </tr>
          </thead>
          <tbody>
            {PLAN_FEATURES.map((row, index) => (
              <tr
                key={row.featureKey}
                className={index < PLAN_FEATURES.length - 1 ? 'border-b border-border' : ''}
              >
                <td className="py-3 px-2 text-text-primary">{t(`plan.table.${row.featureKey}`)}</td>
                <td className={`text-center py-3 px-2 ${getCellHighlight('free')}`}>
                  {renderValue(row.free)}
                </td>
                <td className={`text-center py-3 px-2 ${getCellHighlight('premium')}`}>
                  {renderValue(row.premium)}
                </td>
                <td className={`text-center py-3 px-2 ${getCellHighlight('enterprise')}`}>
                  {renderValue(row.enterprise)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {/* Collapsible Technical Details */}
      <div className="border border-border rounded-lg overflow-hidden">
        <button
          onClick={() => setShowDetails(!showDetails)}
          className="w-full flex items-center justify-between px-4 py-3 bg-surface-hover hover:bg-surface-hover/80 transition-colors"
        >
          <span className="text-sm font-medium text-text-primary flex items-center gap-2">
            <Info className="w-5 h-5" />
            {t('plan.table.technicalDetails')}
          </span>
          <ChevronDown className={`w-4 h-4 text-text-secondary transition-transform ${showDetails ? 'rotate-180' : ''}`} />
        </button>

        {showDetails && (
          <div className="p-4 border-t border-border">
            <p className="text-xs text-text-secondary mb-3">
              {t('plan.table.technicalDetailsDesc')}
            </p>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-border">
                    <th className="text-left py-2 px-2 text-text-secondary font-medium text-xs">{t('plan.table.requestType')}</th>
                    <th className="text-center py-2 px-2 text-text-secondary font-medium text-xs">{t('plan.planNames.free')}</th>
                    <th className="text-center py-2 px-2 text-text-secondary font-medium text-xs">{t('plan.planNames.premium')}</th>
                    <th className="text-center py-2 px-2 text-text-secondary font-medium text-xs">{t('plan.planNames.enterprise')}</th>
                  </tr>
                </thead>
                <tbody>
                  {RPM_DETAILS.map((row, index) => (
                    <tr
                      key={row.featureKey}
                      className={index < RPM_DETAILS.length - 1 ? 'border-b border-border' : ''}
                    >
                      <td className="py-2 px-2 text-text-secondary text-xs">{t(`plan.table.${row.featureKey}`)}</td>
                      <td className={`text-center py-2 px-2 text-xs font-mono ${getCellHighlight('free')}`}>
                        {row.free}
                      </td>
                      <td className={`text-center py-2 px-2 text-xs font-mono ${getCellHighlight('premium')}`}>
                        {row.premium}
                      </td>
                      <td className={`text-center py-2 px-2 text-xs font-mono ${getCellHighlight('enterprise')}`}>
                        {row.enterprise}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
