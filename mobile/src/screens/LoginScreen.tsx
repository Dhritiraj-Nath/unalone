import React, { useState } from 'react';
import {
  KeyboardAvoidingView,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Ionicons } from '@expo/vector-icons';
import { PillButton } from '../components/PillButton';
import { WarmCard } from '../components/WarmCard';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';
import { AuthStackParamList } from '../navigation/types';

type Props = NativeStackScreenProps<AuthStackParamList, 'Login'>;

export function LoginScreen({ navigation }: Props) {
  const { signIn, preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  const [email, setEmail] = useState('ananya@example.com');
  const [password, setPassword] = useState('password123');
  const [error, setError] = useState<string | null>(null);

  const handleLogin = () => {
    setError(null);
    const res = signIn({ email, password });
    if (!res.ok) {
      setError(res.error ?? 'Could not log in. Please try again.');
    }
  };

  return (
    <SafeAreaView
      style={[styles.safe, { backgroundColor: theme.colors.background }]}
      edges={['top', 'bottom']}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.flex}
      >
        <ScrollView
          contentContainerStyle={[styles.scroll, { padding: theme.spacing.sm }]}
          keyboardShouldPersistTaps="handled"
        >
          <View style={styles.brandHeader}>
            <View
              style={[
                styles.circleMarkOuter,
                { backgroundColor: theme.colors.accentSoft },
              ]}
              accessibilityElementsHidden
              importantForAccessibility="no"
            >
              <View
                style={[
                  styles.circleMarkInner,
                  { backgroundColor: theme.colors.accent },
                ]}
              />
            </View>
            <Text style={[theme.typography.screenTitle, { color: theme.colors.text }]}>
              Welcome back
            </Text>
            <Text
              style={[
                theme.typography.body,
                styles.subtitle,
                { color: theme.colors.textSecondary },
              ]}
            >
              Find friendly, small-group meetups in public places nearby.
            </Text>
          </View>

          <WarmCard>
            <Text style={[theme.typography.label, { color: theme.colors.text }]}>
              Email
            </Text>
            <TextInput
              value={email}
              onChangeText={setEmail}
              placeholder="you@example.com"
              placeholderTextColor={theme.colors.textSecondary}
              autoCapitalize="none"
              keyboardType="email-address"
              autoComplete="email"
              style={[
                theme.typography.body,
                styles.input,
                {
                  color: theme.colors.text,
                  backgroundColor: theme.colors.background,
                  borderColor: theme.colors.border,
                  borderRadius: theme.radii.input,
                  minHeight: theme.minTouchTarget,
                },
              ]}
              accessibilityLabel="Email address"
            />

            <Text
              style={[
                theme.typography.label,
                { color: theme.colors.text, marginTop: theme.spacing.sm },
              ]}
            >
              Password
            </Text>
            <TextInput
              value={password}
              onChangeText={setPassword}
              placeholder="Your password"
              placeholderTextColor={theme.colors.textSecondary}
              secureTextEntry
              autoCapitalize="none"
              style={[
                theme.typography.body,
                styles.input,
                {
                  color: theme.colors.text,
                  backgroundColor: theme.colors.background,
                  borderColor: theme.colors.border,
                  borderRadius: theme.radii.input,
                  minHeight: theme.minTouchTarget,
                },
              ]}
              accessibilityLabel="Password"
            />

            {error ? (
              <View
                accessibilityRole="alert"
                style={[
                  styles.errorBox,
                  {
                    backgroundColor: theme.colors.dangerBg,
                    borderRadius: theme.radii.input,
                    marginTop: theme.spacing.xs,
                  },
                ]}
              >
                <Ionicons
                  name="alert-circle-outline"
                  size={18}
                  color={theme.colors.dangerText}
                  style={{ marginRight: 8 }}
                />
                <Text style={[theme.typography.caption, styles.flex, { color: theme.colors.dangerText }]}>
                  {error}
                </Text>
              </View>
            ) : null}

            <PillButton
              label="Log in"
              onPress={handleLogin}
              fullWidth
              style={{ marginTop: theme.spacing.md }}
            />
          </WarmCard>

          <View style={styles.footer}>
            <Text style={[theme.typography.body, { color: theme.colors.textSecondary }]}>
              New to Unalone?
            </Text>
            <PillButton
              label="Create account"
              variant="ghost"
              onPress={() => navigation.navigate('SignUp')}
            />
          </View>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  flex: { flex: 1 },
  scroll: { flexGrow: 1, justifyContent: 'center', paddingBottom: 32 },
  brandHeader: {
    alignItems: 'center',
    marginBottom: 24,
  },
  circleMarkOuter: {
    width: 64,
    height: 64,
    borderRadius: 32,
    alignItems: 'center',
    justifyContent: 'center',
    marginBottom: 16,
  },
  circleMarkInner: {
    width: 28,
    height: 28,
    borderRadius: 14,
  },
  subtitle: {
    textAlign: 'center',
    marginTop: 6,
    maxWidth: 320,
  },
  input: {
    borderWidth: 1,
    paddingHorizontal: 14,
    paddingVertical: 10,
    marginTop: 6,
  },
  errorBox: {
    flexDirection: 'row',
    alignItems: 'center',
    padding: 12,
  },
  footer: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: 16,
  },
});
