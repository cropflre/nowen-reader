import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/data/services/cache_service.dart';
import 'package:nowen_reader/data/services/offline_library_service.dart';
import 'package:nowen_reader/features/audiobook/audiobook_casting.dart';
import 'package:nowen_reader/features/audiobook/audiobook_models.dart';
import 'package:nowen_reader/features/audiobook/audiobook_text.dart';
import 'package:nowen_reader/features/audiobook/engine/system_tts_engine.dart';

/// 服务端清单示例（docs/AUDIOBOOK_NEURAL_TTS.md 3.7）。
const _serverManifest = '''
{
  "version": 1,
  "comicId": "abc",
  "chapterIndex": 3,
  "title": "第四章 雨夜",
  "contentHash": "1f2e3d4c5b6a7980",
  "source": "ai",
  "model": "gpt-4o-mini",
  "tts": {"enabled": true, "provider": "edge", "format": "mp3", "mimeType": "audio/mpeg", "rate": 1.0, "multiVoice": true,
          "casting": {"narrator": "zh-CN-XiaoxiaoNeural", "male": ["zh-CN-YunxiNeural", "zh-CN-YunjianNeural"], "female": ["zh-CN-XiaoyiNeural"], "thought": "zh-CN-XiaoxiaoNeural", "system": "zh-CN-YunyangNeural"}},
  "segmentCount": 3,
  "cachedCount": 1,
  "segments": [
    {"index": 0, "type": "narration", "speaker": "", "text": "夜色渐深。", "pauseAfterMs": 450,
     "paragraph": 0, "voiceRole": "narrator", "voiceSlot": 0, "voice": "zh-CN-XiaoxiaoNeural",
     "audioKey": "9f86d081884c7d659a2feaa0c55ad015",
     "audioUrl": "/api/comics/abc/chapter/3/audiobook/audio/0?k=9f86d081884c7d659a2feaa0c55ad015&source=ai", "cached": true},
    {"index": 1, "type": "dialogue", "speaker": "林舟", "gender": "male", "emotion": "angry", "text": "“站住！”", "pauseAfterMs": 600,
     "paragraph": -1, "voiceRole": "male", "voiceSlot": 1, "castIndex": 1, "voice": "zh-CN-YunjianNeural", "audioKey": "k1", "audioUrl": "/api/x/1", "cached": false},
    {"index": 2, "type": "thought", "speaker": "", "text": "他会回来吗？", "pauseAfterMs": "300",
     "paragraph": "-1", "voiceRole": "MYSTERY", "voiceSlot": "0", "cached": "true", "futureField": {"nested": 1}}
  ],
  "warning": "tts_segment_skipped",
  "generatedAt": "2026-12-05T08:00:00Z"
}
''';

void main() {
  group('服务端清单解析', () {
    test('完整解析，字段与服务端契约一致', () {
      final script = AudioBookChapterScript.fromJson(
          jsonDecode(_serverManifest) as Map<String, dynamic>);
      expect(script.comicId, 'abc');
      expect(script.chapterIndex, 3);
      expect(script.contentHash, '1f2e3d4c5b6a7980');
      expect(script.source, 'ai');
      expect(script.tts.enabled, isTrue);
      expect(script.tts.format, 'mp3');
      expect(script.tts.casting?.male,
          ['zh-CN-YunxiNeural', 'zh-CN-YunjianNeural']);
      expect(script.warning, 'tts_segment_skipped');
      expect(script.generatedAt, DateTime.utc(2026, 12, 5, 8));
      expect(script.length, 3);

      final first = script.segments[0];
      expect(first.audioUrl,
          startsWith('/api/comics/abc/chapter/3/audiobook/audio/0?k='));
      expect(first.cached, isTrue);
      expect(first.paragraph, 0);

      final dialogue = script.segments[1];
      expect(dialogue.type, 'dialogue');
      expect(dialogue.speaker, '林舟');
      expect(dialogue.gender, 'male');
      expect(dialogue.emotion, 'angry');
      expect(dialogue.voiceRole, AudioBookVoiceRole.male);
      expect(dialogue.voiceSlot, 1);
      expect(dialogue.castIndex, 1);
      expect(first.castIndex, -1, reason: '旁白没有角色表序号');
    });

    test('容错：数字可为字符串、未知角色归旁白、未知字段忽略、缺音频的段保留', () {
      final script = AudioBookChapterScript.fromJson(
          jsonDecode(_serverManifest) as Map<String, dynamic>);
      final thought = script.segments[2];
      expect(thought.pauseAfterMs, 300);
      expect(thought.paragraph, -1);
      expect(thought.voiceRole, AudioBookVoiceRole.narrator);
      expect(thought.cached, isTrue);
      expect(thought.audioUrl, isEmpty, reason: '个别段合成失败时没有音频，由端侧/系统兜底');
    });

    test('空文本与非对象分段被丢弃并重新编号；缺字段取默认值', () {
      final script = AudioBookChapterScript.fromJson({
        'segments': [
          {'index': 5, 'text': '  '},
          'not-a-map',
          {'index': 9, 'text': '第一句。', 'pauseAfterMs': 99999},
          {'text': '第二句。'},
        ],
      });
      expect(script.segments.map((s) => s.index), [0, 1]);
      expect(script.segments.map((s) => s.text), ['第一句。', '第二句。']);
      expect(script.segments.first.pauseAfterMs, 10000, reason: '停顿上限 10 秒');
      expect(script.source, 'local');
      expect(script.language, 'zh-CN');
      expect(script.tts.enabled, isFalse);
      expect(script.complete, isFalse);
    });

    test('离线音频包 manifest：complete / voiceSignature / file / bytes 往返不丢失', () {
      final server = AudioBookChapterScript.fromJson(
          jsonDecode(_serverManifest) as Map<String, dynamic>);
      final offline = server.copyWith(
        segments: [
          for (final (i, segment) in server.segments.indexed)
            segment.copyWith(
              index: i,
              file: '${i.toString().padLeft(4, '0')}.mp3',
              bytes: 1000 + i,
              cached: true,
            ),
        ],
        complete: true,
        createdAt: DateTime.utc(2026, 12, 5),
        voiceSignature: 'edge|zh-CN-XiaoxiaoNeural|1',
      );
      final restored = AudioBookChapterScript.fromJson(
          jsonDecode(jsonEncode(offline.toJson())) as Map<String, dynamic>);
      expect(restored.complete, isTrue);
      expect(restored.voiceSignature, 'edge|zh-CN-XiaoxiaoNeural|1');
      expect(restored.createdAt, DateTime.utc(2026, 12, 5));
      expect(restored.contentHash, server.contentHash);
      expect(restored.segments.map((s) => s.file),
          ['0000.mp3', '0001.mp3', '0002.mp3']);
      expect(restored.segments.map((s) => s.bytes), [1000, 1001, 1002]);
      expect(restored.segments[1].speaker, '林舟');
      expect(restored.segments[1].voiceRole, AudioBookVoiceRole.male);
      expect(jsonEncode(restored.toJson()), jsonEncode(offline.toJson()));
    });

    test('未完成的离线章节不会被标成 complete', () {
      final partial = AudioBookChapterScript.fromJson({
        'comicId': 'abc',
        'segments': [
          {'text': '一句。', 'file': '0000.mp3'},
        ],
      });
      expect(partial.complete, isFalse);
      expect(partial.toJson().containsKey('complete'), isFalse);
    });
  });

  group('离线书籍 manifest 向后兼容', () {
    // 升级前写入 SharedPreferences 的格式（没有 audio 字段）。
    const legacyJson = {
      'comicId': 'book-1',
      'serverUrl': 'https://nas.example:8080/reader',
      'title': '旧书',
      'isNovel': true,
      'totalChapters': 120,
      'chapterTitles': {'0': '序章', '1': '第一章'},
      'cachedAt': '2026-10-01T12:00:00.000',
    };

    test('旧 JSON 照常解析，音频计划为空，序列化后不新增字段', () {
      final manifest =
          OfflineBookManifest.fromJson(Map<String, dynamic>.from(legacyJson));
      expect(manifest.comicId, 'book-1');
      expect(manifest.serverUrl, 'https://nas.example:8080/reader');
      expect(manifest.totalChapters, 120);
      expect(manifest.chapterTitles, {0: '序章', 1: '第一章'});
      expect(manifest.cachedAt, DateTime(2026, 10, 1, 12));
      expect(manifest.audio, isNull);
      final json = manifest.toJson();
      expect(json.keys.toSet(), legacyJson.keys.toSet());
      expect(jsonEncode(json['chapterTitles']),
          jsonEncode(legacyJson['chapterTitles']));
    });

    test('带音频计划的新 JSON 往返一致', () {
      final plan = OfflineAudioPlan.forMode(OfflineAudioPlan.modeNext10,
          fromChapter: 5, totalChapters: 120, multiVoice: false);
      final manifest =
          OfflineBookManifest.fromJson(Map<String, dynamic>.from(legacyJson))
              .copyWith(audio: plan);
      final restored = OfflineBookManifest.fromJson(
          jsonDecode(jsonEncode(manifest.toJson())) as Map<String, dynamic>);
      expect(restored.audio?.mode, OfflineAudioPlan.modeNext10);
      expect(restored.audio?.fromChapter, 5);
      expect(restored.audio?.toChapter, 15);
      expect(restored.audio?.multiVoice, isFalse);
      expect(restored.copyWith(clearAudio: true).audio, isNull);
    });

    test('损坏的音频字段被忽略，不影响其余数据', () {
      for (final broken in [
        'next10',
        42,
        {'mode': 'next10'},
        {'mode': 'next10', 'fromChapter': 9, 'toChapter': 3},
        {'mode': 'next10', 'fromChapter': -1, 'toChapter': 3},
      ]) {
        final manifest =
            OfflineBookManifest.fromJson({...legacyJson, 'audio': broken});
        expect(manifest.audio, isNull, reason: '$broken');
        expect(manifest.title, '旧书');
      }
      final tolerant = OfflineAudioPlan.tryParse(
          {'mode': 'weird', 'fromChapter': '2', 'toChapter': 4.0});
      expect(tolerant?.mode, OfflineAudioPlan.modeAll);
      expect(tolerant?.chapterCount, 2);
    });

    test('音频计划：后续 10 / 30 章与全书的章节范围', () {
      final next10 = OfflineAudioPlan.forMode(OfflineAudioPlan.modeNext10,
          fromChapter: 115, totalChapters: 120);
      expect((next10.fromChapter, next10.toChapter), (115, 120));
      expect(next10.covers(119), isTrue);
      expect(next10.covers(120), isFalse);

      final next30 = OfflineAudioPlan.forMode(OfflineAudioPlan.modeNext30,
          fromChapter: 10, totalChapters: 120);
      expect(next30.chapterCount, 30);

      final all = OfflineAudioPlan.forMode(OfflineAudioPlan.modeAll,
          fromChapter: 50, totalChapters: 120);
      expect((all.fromChapter, all.toChapter), (0, 120));

      final clamped = OfflineAudioPlan.forMode(OfflineAudioPlan.modeNext10,
          fromChapter: 999, totalChapters: 3);
      expect((clamped.fromChapter, clamped.toChapter), (2, 3));
    });
  });

  group('CacheEntry 元数据向后兼容', () {
    const legacy = {
      'comicId': 'book-1',
      'title': '旧书',
      'isNovel': true,
      'totalPages': 120,
      'cachedPages': 120,
      'totalBytes': 4096,
      'status': 'cached',
      'createdAt': '2026-10-01T12:00:00.000',
      'updatedAt': '2026-10-02T12:00:00.000',
      'errorMessage': null,
    };

    test('旧元数据没有音频字段：默认 0，且序列化不新增字段', () {
      final entry = CacheEntry.fromJson(Map<String, dynamic>.from(legacy));
      expect(entry.status, CacheStatus.cached);
      expect(entry.isComplete, isTrue);
      expect(entry.audioBytes, 0);
      expect(entry.audioChapters, 0);
      expect(entry.toJson().keys.toSet(), legacy.keys.toSet());
    });

    test('音频占用往返，copyWith 保留音频字段', () {
      final entry = CacheEntry.fromJson({
        ...legacy,
        'audioBytes': 5242880,
        'audioChapters': 10,
      });
      expect(entry.audioBytes, 5242880);
      expect(entry.audioChapters, 10);
      final copied = entry.copyWith(cachedPages: 100);
      expect(copied.audioBytes, 5242880);
      expect(copied.audioChapters, 10);
      final restored = CacheEntry.fromJson(
          jsonDecode(jsonEncode(entry.toJson())) as Map<String, dynamic>);
      expect(restored.audioBytes, 5242880);
      expect(restored.audioChapters, 10);
    });
  });

  group('分段切分（与 Go SplitSpeechText 同一套规则）', () {
    test('段落停顿、对白识别、纯标点并入上一段、短句合并', () {
      final segments =
          buildRuleAudioBookSegments('第一章 风起\n“你来了。”\n……\n他点点头。她笑了。');
      expect(segments.map((s) => s.text), ['第一章 风起', '“你来了。”', '他点点头。她笑了。']);
      expect(
          segments.map((s) => s.type), ['narration', 'dialogue', 'narration']);
      expect(segments.map((s) => s.pauseAfterMs), [
        audioBookPauseParagraphMs,
        audioBookPauseParagraphMs,
        audioBookPauseParagraphMs,
      ]);
      expect(segments.map((s) => s.paragraph), [0, 1, 3],
          reason: 'paragraph 是非空段落序号，用于句级高亮');
      expect(segments.map((s) => s.index), [0, 1, 2]);
      expect(buildRuleAudioBookSegments('  \n……\n'), isEmpty);
    });

    test('长段落按句切分且不超过 140 字，拼回原文不丢字', () {
      final paragraph = '${'字' * 40}。' * 8;
      final run = '无' * 400;
      final segments = buildRuleAudioBookSegments('$paragraph\n$run');
      expect(segments.every((s) => s.text.runes.length <= 140), isTrue);
      final rebuilt = segments.map((s) => s.text).join();
      expect(rebuilt, '$paragraph$run');
      expect(
          segments.where((s) => s.pauseAfterMs == audioBookPauseInParagraphMs),
          isNotEmpty,
          reason: '段内句间是短停顿');
    });

    test('本地剧本与服务端 contentHash 一致（sha256 前 8 字节）', () {
      const text = '第一章 雨夜\n“站住！”林舟喝道。\n……\n她回头笑了笑。';
      expect(
          normalizeAudioBookText(
              '﻿  第一章   雨夜 \r\n\r\n“站住！”林舟喝道。\r……\n她回头笑了笑。\n'),
          text);
      expect(audioBookContentHash(text), 'e40f9d18019ef2f8');
      final script = buildLocalAudioBookScript(const AudioBookChapterRef(
        comicId: 'abc',
        chapterIndex: 1,
        text: text,
      ));
      expect(script.contentHash, 'e40f9d18019ef2f8');
      expect(script.source, 'local');
      expect(script.language, 'zh-CN');
      expect(script.segments.first.text, '第一章 雨夜');
    });
  });

  group('多角色与断点', () {
    test('角色哈希：FNV-1a 32 位，与 Go / Web 端相同的测试向量', () {
      expect(audioBookSpeakerHash(''), 0x811c9dc5);
      expect(audioBookSpeakerHash('a'), 0xe40c292c);
      expect(audioBookSpeakerHash('foobar'), 0xbf9cf968);
      expect(audioBookSpeakerHash('林舟'), 0xfaf276eb);
      expect(audioBookSpeakerHash('  FooBar '), audioBookSpeakerHash('foobar'));
    });

    test('角色映射与音色池选位稳定', () {
      expect(audioBookVoiceRoleFor('dialogue', '女'), AudioBookVoiceRole.female);
      expect(
          audioBookVoiceRoleFor('dialogue', ''), AudioBookVoiceRole.narrator);
      expect(audioBookVoiceRoleFor('thought', ''), AudioBookVoiceRole.thought);
      expect(audioBookVoiceSlot('林舟', 3), 0xfaf276eb % 3);
      expect(audioBookVoiceSlot('林舟', 1), 0);
      expect(audioBookVoiceSlot('', 3), 0);
    });

    test('角色表序号 castIndex：解析与往返，端侧按序号轮转、前几个男角色互不撞声', () {
      final segment = AudioBookSegment.fromJson({
        'index': 4,
        'type': 'dialogue',
        'speaker': '张三',
        'gender': 'male',
        'text': '“我先说。”',
        'voiceRole': 'male',
        'castIndex': 0,
      });
      expect(segment.castIndex, 0);
      expect(segment.toJson()['castIndex'], 0, reason: '0 是有效序号，必须写出');
      expect(segment.copyWith(cached: true).castIndex, 0);
      expect(AudioBookSegment.fromJson(segment.toJson()).castIndex, 0);

      // 旧清单没有 castIndex：取 -1，序列化时也不新增字段。
      final legacy = AudioBookSegment.fromJson({'index': 0, 'text': '旁白。'});
      expect(legacy.castIndex, -1);
      expect(legacy.toJson().containsKey('castIndex'), isFalse);
      expect(
          AudioBookSegment.fromJson({'text': 'x', 'castIndex': '-7'}).castIndex,
          -1);
      expect(
          AudioBookSegment.fromJson({'text': 'x', 'castIndex': '3'}).castIndex,
          3);

      // 选位：有序号按序号轮转（与 Go ResolveTTSVoice 一致），没有则退回名字哈希。
      expect(audioBookVoiceSlot('林舟', 3, castIndex: 4), 1);
      expect(audioBookVoiceSlot('林舟', 3, castIndex: -1), 0xfaf276eb % 3);
      expect(audioBookVoiceSlot('林舟', 1, castIndex: 5), 0);

      const map = OnDeviceSpeakerMap(
          narrator: [3], male: [59, 87, 63, 91], female: [4, 5]);
      AudioBookSegment male(String name, int castIndex) => AudioBookSegment(
            index: 0,
            text: '“……”',
            type: 'dialogue',
            speaker: name,
            gender: 'male',
            voiceRole: AudioBookVoiceRole.male,
            castIndex: castIndex,
          );
      expect([for (var i = 0; i < 4; i++) map.speakerFor(male('角色$i', i))],
          [59, 87, 63, 91]);
      expect(map.speakerFor(male('角色4', 4)), 59, reason: '超过池大小后轮转');
      expect(map.speakerFor(male('林舟', -1)), [59, 87, 63, 91][0xfaf276eb % 4]);
      expect(
          map.speakerFor(
              const AudioBookSegment(index: 0, text: '夜。', castIndex: 2)),
          3,
          reason: '旁白不受 castIndex 影响');
    });

    test('断点续听：按章节 + 分段恢复，正文变化时回到章首或按文本找回', () {
      final script = AudioBookChapterScript(
        comicId: 'abc',
        chapterIndex: 1,
        contentHash: 'h1',
        segments: [
          for (final (i, text) in ['甲句。', '乙句。', '丙句。', '丁句。'].indexed)
            AudioBookSegment(index: i, text: text),
        ],
      );
      expect(
          const AudioBookResumePoint(
                  chapterIndex: 1, segmentIndex: 2, contentHash: 'h1')
              .resolveIn(script),
          2);
      expect(
          const AudioBookResumePoint(
                  chapterIndex: 1, segmentIndex: 2, contentHash: 'old')
              .resolveIn(script),
          0,
          reason: '正文变了且没有文本提示：回到章首');
      expect(
          const AudioBookResumePoint(
                  chapterIndex: 1,
                  segmentIndex: 0,
                  contentHash: 'old',
                  textHint: '丙句')
              .resolveIn(script),
          2,
          reason: '引擎切换导致编号变化：按文本找回');
      expect(
          const AudioBookResumePoint(chapterIndex: 1, segmentIndex: 99)
              .resolveIn(script),
          3);
      final point = AudioBookResumePoint.fromJson(const AudioBookResumePoint(
        chapterIndex: 7,
        segmentIndex: 12,
        contentHash: 'h',
        textHint: '提示',
      ).toJson());
      expect((
        point.chapterIndex,
        point.segmentIndex,
        point.contentHash,
        point.textHint
      ), (
        7,
        12,
        'h',
        '提示'
      ));
    });
  });
}
