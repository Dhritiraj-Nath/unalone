import React, { useState } from 'react';
import {
  KeyboardAvoidingView,
  Platform,
  Pressable,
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
import { LANGUAGE_OPTIONS } from '../data/mockData';
import { useTheme } from '../hooks/useTheme';
import { AuthStackParamList } from '../navigation/types';

type Props = NativeStackScreenProps<AuthStackParamList, 'SignUp'>;

export function SignUpScreen({ navigation }: Props) {
  const { signUp, preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  const [displayName, setDisplayName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [dob, setDob] = useState('');
  const [bio, setBio] = useState('');
  const [languages, setLanguages] = useState<string[]>(['English']);
  const [confirmedAdult, setConfirmedAdult] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const toggleLanguage = (lang: string) => {
    setLanguages((prev) =>
      prev.includes(lang)
        ? prev.length > 1
          ? prev.filter((item) => item !== lang)
          : prev
        : [...prev, lang]
    );
  };

  const handleSubmit = () => {
    setError(null);
    if (!confirmedAdult) {
      setError('Please confirm that you are 18 or older to join Unalone.');
      return;
    }
    const result = signUp({
      display_name: displayName,
      email,
      password,
      date_of_birth: dob,
      bio,
      languages,
    });
    if (!result.ok) {
      setError(result.error ?? 'Could not create your account. Please check the fields.');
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
          contentContainerStyle={[
            styles.scroll,
            { padding: theme.spacing.sm },
          ]}
          keyboardShouldPersistTaps="handled"
        >
          <View style={{ marginBottom: theme.spacing.md }}>
            <Text style={[theme.typography.screenTitle, { color: theme.colors.text }]}>
              Create your account
            </Text>
            <Text
              style={[
                theme.typography.body,
                { color: theme.colors.textSecondary, marginTop: theme.spacing.tight },
              ]}
            >
              A calm space to join small, public meetups nearby. Adults 18+ only.
            </Text>
          </View>

          <WarmCard>
            <Text style={[theme.typography.label, { color: theme.colors.text }]}>
              Display name
            </Text>
            <TextInput
              value={displayName}
              onChangeText={setDisplayName}
              placeholder="How others will greet you"
              placeholderTextColor={theme.colors.textSecondary}
              autoCapitalize="words"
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
              accessibilityLabel="Display name"
            />

            <Text
              style={[
                theme.typography.label,
                { color: theme.colors.text, marginTop: theme.spacing.sm },
              ]}
            >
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
              placeholder="At least 6 characters"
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

            <Text
              style={[
                theme.typography.label,
                { color: theme.colors.text, marginTop: theme.spacing.sm },
              ]}
            >
              Date of birth (18+)
            </Text>
            <TextInput
              value={dob}
              onChangeText={setDob}
              placeholder="YYYY-MM-DD (e.g. 1998-06-15)"
              placeholderTextColor={theme.colors.textSecondary}
              keyboardType="numbers-and-punctuation"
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
              accessibilityLabel="Date of birth in year month day format"
              accessibilityHint="You must be at least 18 years old"
            />
            <Text
              style={[
                theme.typography.caption,
                { color: theme.colors.textSecondary, marginTop: theme.spacing.tight },
              ]}
            >
              We only use your birth date to verify eligibility and never show it publicly.
            </Text>

            <Text
              style={[
                theme.typography.label,
                { color: theme.colors.text, marginTop: theme.spacing.sm },
              ]}
            >
              Short bio (optional)
            </Text>
            <TextInput
              value={bio}
              onChangeText={setBio}
              placeholder="A hobby, favorite cafe drink, or why you’re here"
              placeholderTextColor={theme.colors.textSecondary}
              multiline
              style={[
                theme.typography.body,
                styles.input,
                styles.multiline,
                {
                  color: theme.colors.text,
                  backgroundColor: theme.colors.background,
                  borderColor: theme.colors.border,
                  borderRadius: theme.radii.input,
                },
              ]}
              accessibilityLabel="Optional short bio"
            />

            <Text
              style={[
                theme.typography.label,
                { color: theme.colors.text, marginTop: theme.spacing.sm },
              ]}
            >
              Preferred languages (optional)
            </Text>
            <View style={styles.chipRow}>
              {LANGUAGE_OPTIONS.map((lang) => {
                const selected = languages.includes(lang);
                return (
                  <Pressable
                    key={lang}
                    onPress={() => toggleLanguage(lang)}
                    accessibilityRole="checkbox"
                    accessibilityState={{ checked: selected }}
                    style={[
                      styles.chip,
                      {
                        minHeight: theme.minTouchTarget,
                        borderRadius: theme.radii.pill,
                        backgroundColor: selected
                          ? theme.colors.accentSoft
                          : theme.colors.background,
                        borderColor: selected
                          ? theme.colors.accent
                          : theme.colors.border,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        theme.typography.caption,
                        {
                          color: selected
                            ? theme.colors.accent
                            : theme.colors.text,
                        },
                      ]}
                    >
                      {lang}
                    </Text>
                  </Pressable>
                );
              })}
            </View>

            <Pressable
              onPress={() => setConfirmedAdult((v) => !v)}
              accessibilityRole="checkbox"
              accessibilityState={{ checked: confirmedAdult }}
              accessibilityLabel="I confirm I am 18 years old or older"
              style={[
                styles.checkboxRow,
                {
                  minHeight: theme.minTouchTarget,
                  marginTop: theme.spacing.sm,
                },
              ]}
            >
              <Ionicons
                name={confirmedAdult ? 'checkbox' : 'square-outline'}
                size={24}
                color={confirmedAdult ? theme.colors.accent : theme.colors.textSecondary}
                style={{ marginRight: 10 }}
              />
              <Text style={[theme.typography.body, styles.flex, { color: theme.colors.text }]}>
                I confirm I am 18 years old or older.
              </Text>
            </Pressable>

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
              label="Create account"
              onPress={handleSubmit}
              fullWidth
              style={{ marginTop: theme.spacing.md }}
            />
          </WarmCard>

          <View style={styles.footer}>
            <Text style={[theme.typography.body, { color: theme.colors.textSecondary }]}>
              Already have an account?
            </Text>
            <PillButton
              label="Log in"
              variant="ghost"
              onPress={() => navigation.navigate('Login')}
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
  scroll: { flexGrow: 1, paddingBottom: 32 },
  input: {
    borderWidth: 1,
    paddingHorizontal: 14,
    paddingVertical: 10,
    marginTop: 6,
  },
  multiline: {
    minHeight: 80,
    textAlignVertical: 'top',
  },
  chipRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
    marginTop: 8,
  },
  chip: {
    borderWidth: 1.5,
    paddingHorizontal: 14,
    justifyContent: 'center',
    alignItems: 'center',
  },
  checkboxRow: {
    flexDirection: 'row',
    alignItems: 'center',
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
