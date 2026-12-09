import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { useRegister } from '../hooks/useAuth';
import { authErrorKey } from './authErrorKey';

export const MIN_PASSWORD_BYTES = 10;
export const MAX_PASSWORD_BYTES = 128;

export const utf8ByteLength = (value: string): number => new TextEncoder().encode(value).length;

export function useRegisterViewModel() {
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const registerMutation = useRegister();

  const [username, setUsername] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');

  const passwordBytes = utf8ByteLength(password);
  const passwordInvalid =
    password.length > 0 &&
    (passwordBytes < MIN_PASSWORD_BYTES || passwordBytes > MAX_PASSWORD_BYTES);
  const passwordMismatch = confirmPassword.length > 0 && password !== confirmPassword;

  const canSubmit =
    username.trim().length > 0 &&
    email.trim().length > 0 &&
    passwordBytes >= MIN_PASSWORD_BYTES &&
    passwordBytes <= MAX_PASSWORD_BYTES &&
    password === confirmPassword;

  const handleRegister = async () => {
    setError('');

    if (password !== confirmPassword) {
      setError(t('auth.errors.passwordMismatch'));
      return;
    }

    const result = await registerMutation.mutateAsync({ username, email, password });

    if (!result.success) {
      setError(
        result.errorKind
          ? t(authErrorKey('register', result.errorKind))
          : (result.error ?? t('auth.errors.registerRejected')),
      );
    }
  };

  const goToLogin = () => {
    navigate('/auth/login');
  };

  const goToLanding = () => {
    navigate('/');
  };

  return {
    username,
    setUsername,
    email,
    setEmail,
    password,
    setPassword,
    confirmPassword,
    setConfirmPassword,
    passwordInvalid,
    passwordMismatch,
    error,
    handleRegister,
    goToLogin,
    goToLanding,
    isLoading: registerMutation.isPending,
    canSubmit,
  };
}
