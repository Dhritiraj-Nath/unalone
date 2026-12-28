import React, { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { NativeStackScreenProps } from '@react-navigation/native-stack';
import { Ionicons } from '@expo/vector-icons';
import { PillButton } from '../components/PillButton';
import { SafetyActionSheet } from '../components/SafetyActionSheet';
import { WarmCard } from '../components/WarmCard';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';
import { RootStackParamList } from '../navigation/types';
import { PublicUser } from '../types/unalone';

type Props = NativeStackScreenProps<RootStackParamList, 'JoinRequests'>;

export function JoinRequestsScreen({ route, navigation }: Props) {
  const { meetupId } = route.params;
  const {
    meetups,
    joinRequests,
    preview,
    acceptRequest,
    rejectRequest,
    isUserBlocked,
  } = useApp();
  const theme = useTheme(preview.themeOverride);

  const meetup = meetups.find((m) => m.id === meetupId);
  const [notice, setNotice] = useState<string | null>(null);
  const [safetyTarget, setSafetyTarget] = useState<PublicUser | null>(null);

  if (!meetup || meetup.membership_status !== 'creator') {
    return (
      <SafeAreaView style={[styles.safe, { backgroundColor: theme.colors.background }]}>
        <View style={[styles.center, { padding: theme.spacing.md }]}>
          <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
            Only the host can review requests
          </Text>
          <PillButton
            label="Go back"
            onPress={() => navigation.goBack()}
            style={{ marginTop: theme.spacing.sm }}
          />
        </View>
      </SafeAreaView>
    );
  }

  const pending = (joinRequests[meetup.id] ?? []).filter(
    (r) => r.status === 'pending' && !isUserBlocked(r.user_id)
  );
  const spotsLeft = Math.max(0, meetup.max_capacity - meetup.participant_count);

  const handleAccept = (reqId: string, name: string) => {
    const res = acceptRequest(meetup.id, reqId);
    if (!res.ok) {
      setNotice(res.error ?? 'Could not accept this request.');
      return;
    }
    setNotice(`${name} is in! They can now see the exact venue and chat.`);
  };

  const handleReject = (reqId: string, name: string) => {
    rejectRequest(meetup.id, reqId);
    setNotice(`Declined ${name}’s request kindly.`);
  };

  return (
    <SafeAreaView
      style={[styles.safe, { backgroundColor: theme.colors.background }]}
      edges={['bottom']}
    >
      <ScrollView contentContainerStyle={[styles.scroll, { padding: theme.spacing.sm }]}>
        <Text style={[theme.typography.screenTitle, { color: theme.colors.text }]}>
          Join requests
        </Text>
        <Text
          style={[
            theme.typography.caption,
            { color: theme.colors.textSecondary, marginTop: 4 },
          ]}
        >
          {meetup.title} · {spotsLeft} {spotsLeft === 1 ? 'spot' : 'spots'} left
        </Text>

        {notice ? (
          <WarmCard muted style={{ marginTop: theme.spacing.sm }}>
            <Text style={[theme.typography.body, { color: theme.colors.text }]}>
              {notice}
            </Text>
          </WarmCard>
        ) : null}

        <View style={{ marginTop: theme.spacing.sm }}>
          {pending.length === 0 ? (
            <WarmCard style={styles.emptyCard}>
              <Ionicons name="checkmark-done-outline" size={28} color={theme.colors.accent} />
              <Text
                style={[
                  theme.typography.sectionTitle,
                  { color: theme.colors.text, marginTop: theme.spacing.xs, textAlign: 'center' },
                ]}
              >
                All caught up
              </Text>
              <Text
                style={[
                  theme.typography.body,
                  { color: theme.colors.textSecondary, textAlign: 'center', marginTop: 4 },
                ]}
              >
                New requests for this meetup will appear here.
              </Text>
            </WarmCard>
          ) : (
            pending.map((req) => (
              <WarmCard key={req.id} style={{ marginBottom: theme.spacing.sm }}>
                <View style={styles.headerRow}>
                  <View
                    style={[
                      styles.avatar,
                      { backgroundColor: theme.colors.accentSoft },
                    ]}
                  >
                    <Text style={[theme.typography.label, { color: theme.colors.accent }]}>
                      {req.requester.initials}
                    </Text>
                  </View>
                  <View style={styles.flex}>
                    <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
                      {req.requester.display_name}
                    </Text>
                    {req.requester.languages.length > 0 ? (
                      <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                        Speaks {req.requester.languages.join(', ')}
                      </Text>
                    ) : null}
                  </View>
                  <Pressable
                    onPress={() => setSafetyTarget(req.requester)}
                    accessibilityRole="button"
                    accessibilityLabel={`Report or block ${req.requester.display_name}`}
                    style={styles.safetyHit}
                  >
                    <Ionicons
                      name="ellipsis-horizontal"
                      size={22}
                      color={theme.colors.textSecondary}
                    />
                  </Pressable>
                </View>

                {req.requester.bio ? (
                  <Text
                    style={[
                      theme.typography.body,
                      { color: theme.colors.textSecondary, marginTop: theme.spacing.xs },
                    ]}
                  >
                    {req.requester.bio}
                  </Text>
                ) : null}

                {req.message ? (
                  <View
                    style={[
                      styles.noteBox,
                      {
                        backgroundColor: theme.colors.surfaceMuted,
                        borderRadius: theme.radii.input,
                        marginTop: theme.spacing.xs,
                      },
                    ]}
                  >
                    <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                      “{req.message}”
                    </Text>
                  </View>
                ) : null}

                <View style={styles.actionsRow}>
                  <View style={styles.flex}>
                    <PillButton
                      label="Accept"
                      iconName="checkmark-outline"
                      disabled={spotsLeft === 0}
                      onPress={() => handleAccept(req.id, req.requester.display_name)}
                      fullWidth
                    />
                  </View>
                  <View style={styles.flex}>
                    <PillButton
                      label="Reject"
                      variant="outline"
                      iconName="close-outline"
                      onPress={() => handleReject(req.id, req.requester.display_name)}
                      fullWidth
                    />
                  </View>
                </View>
              </WarmCard>
            ))
          )}
        </View>
      </ScrollView>

      <SafetyActionSheet
        visible={safetyTarget !== null}
        targetUser={safetyTarget}
        meetupId={meetup.id}
        onClose={() => setSafetyTarget(null)}
        onActionDone={(msg) => setNotice(msg)}
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  flex: { flex: 1 },
  center: { flex: 1, justifyContent: 'center', alignItems: 'center' },
  scroll: { paddingBottom: 32 },
  emptyCard: {
    alignItems: 'center',
    paddingVertical: 28,
    paddingHorizontal: 20,
  },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'flex-start',
  },
  avatar: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: 12,
  },
  safetyHit: {
    minWidth: 48,
    minHeight: 48,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: -8,
    marginTop: -8,
  },
  noteBox: {
    padding: 12,
  },
  actionsRow: {
    flexDirection: 'row',
    gap: 10,
    marginTop: 14,
  },
});
