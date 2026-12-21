import { Menu, Plus } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate } from 'react-router-dom';
import { usePublicTriggersEnabled } from '../../hooks/usePublicTriggersEnabled';
import { useCreateTriggerModalStore } from '../../stores/createTriggerModalStore';
import { useUIStore } from '../../stores/uiStore';
import { Button } from '../ui/Button';
import { Logo } from '../ui/Logo';

interface LayoutProps {
  children: React.ReactNode;
  hideHeader?: boolean;
}

export const Layout: React.FC<LayoutProps> = ({ children, hideHeader = false }) => {
  const navigate = useNavigate();
  const location = useLocation();
  const { t } = useTranslation('common');
  const { publicTriggersEnabled } = usePublicTriggersEnabled();
  const { isMobileMenuOpen, toggleMobileMenu, closeMobileMenu } = useUIStore();
  const openCreateTriggerModal = useCreateTriggerModalStore((state) => state.open);

  const isActive = (path: string) => location.pathname === path;

  const handleNavigation = (path: string) => {
    navigate(path);
    closeMobileMenu();
  };

  return (
    <div className="relative flex h-auto min-h-screen w-full flex-col bg-background group/design-root overflow-x-hidden">
      {!hideHeader && (
        <header className="flex items-center justify-between bg-background p-4 sticky top-0 z-50 border-b border-border">
          <div className="flex items-center gap-4">
            {/* Mobile Menu Button */}
            <button
              onClick={toggleMobileMenu}
              className="md:hidden text-text-primary p-1"
            >
              <Menu className="w-5 h-5" />
            </button>

            {/* Logo */}
            <div
              onClick={() => navigate('/')}
              className="flex items-center gap-2 cursor-pointer"
            >
              <Logo className="size-8 flex-none text-primary" aria-hidden />
              <span className="font-hero text-xl font-bold text-text-primary">
                {t('brand')}
              </span>
            </div>

            {/* Desktop Nav */}
            <nav className="hidden md:flex items-center gap-1 ml-6">
              <button
                onClick={() => navigate('/dashboard')}
                className={`px-3 py-1.5 rounded-md text-sm font-medium transition-colors ${isActive('/dashboard') ? 'bg-primary/20 text-primary-text' : 'text-text-secondary hover:text-text-primary'}`}
              >
                {t('nav.dashboard')}
              </button>
              {publicTriggersEnabled && (
                <button
                  onClick={() => navigate('/explore')}
                  className={`px-3 py-1.5 rounded-md text-sm font-medium transition-colors ${isActive('/explore') ? 'bg-primary/20 text-primary-text' : 'text-text-secondary hover:text-text-primary'}`}
                >
                  {t('nav.explore')}
                </button>
              )}
              <button
                onClick={() => navigate('/docs')}
                className={`px-3 py-1.5 rounded-md text-sm font-medium transition-colors ${location.pathname.startsWith('/docs') ? 'bg-primary/20 text-primary-text' : 'text-text-secondary hover:text-text-primary'}`}
              >
                {t('nav.docs')}
              </button>
            </nav>
          </div>

          <div className="flex items-center gap-2">
            {location.pathname === '/dashboard' && (
              <Button
                onClick={openCreateTriggerModal}
                className="hidden sm:flex text-sm py-1.5 h-9"
                icon={<Plus className="w-5 h-5" />}
              >
                {t('nav.createNew')}
              </Button>
            )}
            <div
              onClick={() => navigate('/settings')}
              className="size-8 rounded-full bg-surface-hover flex items-center justify-center text-xs font-bold text-text-primary cursor-pointer hover:ring-2 ring-primary"
            >
              U
            </div>
          </div>

          {/* Mobile Menu Dropdown */}
          {isMobileMenuOpen && (
            <div className="absolute top-full left-0 w-full bg-background border-b border-border p-4 flex flex-col gap-2 md:hidden">
              <button
                onClick={() => handleNavigation('/dashboard')}
                className={`p-3 rounded-md text-left text-base font-medium ${isActive('/dashboard') ? 'bg-surface text-text-primary' : 'text-text-secondary'}`}
              >
                {t('nav.dashboard')}
              </button>
              {publicTriggersEnabled && (
                <button
                  onClick={() => handleNavigation('/explore')}
                  className={`p-3 rounded-md text-left text-base font-medium ${isActive('/explore') ? 'bg-surface text-text-primary' : 'text-text-secondary'}`}
                >
                  {t('nav.explore')}
                </button>
              )}
              <button
                onClick={() => handleNavigation('/docs')}
                className={`p-3 rounded-md text-left text-base font-medium ${location.pathname.startsWith('/docs') ? 'bg-surface text-text-primary' : 'text-text-secondary'}`}
              >
                {t('nav.docs')}
              </button>
              <button
                onClick={() => handleNavigation('/settings')}
                className={`p-3 rounded-md text-left text-base font-medium ${location.pathname.startsWith('/settings') ? 'bg-surface text-text-primary' : 'text-text-secondary'}`}
              >
                {t('nav.settings')}
              </button>
            </div>
          )}
        </header>
      )}
      <main className="flex-1 flex flex-col h-full">
        {children}
      </main>
    </div>
  );
};
