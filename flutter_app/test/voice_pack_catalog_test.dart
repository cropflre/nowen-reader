import 'dart:convert';
import 'dart:io';
import 'dart:math' as math;

import 'package:flutter_test/flutter_test.dart';
import 'package:nowen_reader/features/audiobook/ondevice/voice_pack_catalog.dart';
import 'package:nowen_reader/features/audiobook/ondevice/voice_pack_manager.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  group('内置语音包目录', () {
    test('每个包都有官方下载地址、SHA256 与体积；id 唯一', () {
      expect(builtinVoicePacks, isNotEmpty);
      final ids = builtinVoicePacks.map((pack) => pack.id).toList();
      expect(ids.toSet().length, ids.length);
      for (final pack in builtinVoicePacks) {
        expect(pack.downloads, isNotEmpty, reason: pack.id);
        expect(pack.sampleRate, greaterThan(0), reason: pack.id);
        expect(pack.rootDir, isNotEmpty, reason: pack.id);
        expect(pack.languages, contains('zh'), reason: pack.id);
        for (final download in pack.downloads) {
          expect(
              download.url,
              startsWith(
                  'https://github.com/k2-fsa/sherpa-onnx/releases/download/'),
              reason: pack.id);
          expect(download.sha256, matches(RegExp(r'^[0-9a-f]{64}$')),
              reason: download.url);
          expect(download.sizeBytes, greaterThan(0), reason: download.url);
        }
        expect(pack.totalBytes,
            pack.downloads.fold<int>(0, (sum, item) => sum + item.sizeBytes));
      }
    });

    test('JSON 往返一致（已安装包的 pack.json 使用同一格式）', () {
      for (final pack in builtinVoicePacks) {
        final encoded = jsonEncode(pack.toJson());
        final restored =
            VoicePackSpec.fromJson(jsonDecode(encoded) as Map<String, dynamic>);
        expect(jsonEncode(restored.toJson()), encoded, reason: pack.id);
        expect(restored.isMultiSpeaker, pack.isMultiSpeaker);
      }
    });

    test('容错解析：未知类型、缺字段不会抛错', () {
      final spec = VoicePackSpec.fromJson({
        'id': 'custom',
        'type': 'future-model',
        'downloads': 'oops',
        'speakerNames': {'3': '晓晓', 'x': '忽略'},
      });
      expect(spec.id, 'custom');
      expect(spec.type, VoicePackModelType.vits);
      expect(spec.downloads, isEmpty);
      expect(spec.speakerNames, {3: '晓晓'});
      expect(spec.maleVoices, 0, reason: '自定义包的性别未知');
      expect(spec.tags, isEmpty);
      expect(VoicePackSpec.fromJson({'maleVoices': '2'}).maleVoices, 2);
    });

    test('多说话人模型：男女音色池互不重叠、无重复，标注与性别一致', () {
      final multi =
          builtinVoicePacks.where((pack) => pack.isMultiSpeaker).toList();
      expect(multi.length, greaterThanOrEqualTo(2));
      for (final pack in multi) {
        final male = pack.speakers.male;
        final female = pack.speakers.female;
        expect(pack.speakers.narrator, isNotEmpty, reason: pack.id);
        expect(male.toSet().length, male.length, reason: '${pack.id} 男声池有重复');
        expect(female.toSet().length, female.length, reason: pack.id);
        expect(male.toSet().intersection(female.toSet()), isEmpty,
            reason: pack.id);
        for (final id in male) {
          expect(pack.speakerNames[id], startsWith('男声'),
              reason: '${pack.id} #$id');
          expect(pack.speakerGender(id), 'male');
        }
        for (final id in female) {
          expect(pack.speakerNames[id], startsWith('女声'),
              reason: '${pack.id} #$id');
          expect(pack.speakerGender(id), 'female');
        }
        expect(pack.maleVoices, greaterThanOrEqualTo(male.length),
            reason: pack.id);
        expect(pack.femaleVoices, greaterThanOrEqualTo(female.length),
            reason: pack.id);
        expect(pack.tags, contains('多角色'));
      }
    });

    test('Kokoro v1.1：12 个男角色音色取自 58~102 号男声，前三个高低音各不相同', () {
      final kokoro = builtinVoicePack('kokoro-int8-multi-lang-v1_1')!;
      final male = kokoro.speakers.male;
      expect(male.length, 12);
      expect(male.every((id) => id >= 58 && id <= 102), isTrue);
      expect(male, isNot(contains(kokoro.speakers.system.first)),
          reason: '系统提示音不与角色撞声');
      String pitch(int id) => kokoro.speakerNames[id]!.split(' · ').last;
      expect({pitch(male[0]), pitch(male[1]), pitch(male[2])}.length, 3);
      // 45 个中文男声都可选作旁白。
      for (var id = 58; id <= 102; id++) {
        expect(kokoro.speakerNames[id], startsWith('男声 zm_'), reason: '#$id');
      }
      expect(kokoro.maleVoices, 45);
      expect(kokoro.femaleVoices, 55);
      expect(kokoro.tags, ['多角色', '男声 45 个', '女声 55 个', '中英']);
    });

    test('提供多个带男声的离线语音包，其中有小体积的单一男声', () {
      final withMale =
          builtinVoicePacks.where((pack) => pack.maleVoices > 0).toList();
      expect(
          withMale.map((pack) => pack.id),
          containsAll([
            'kokoro-int8-multi-lang-v1_1',
            'kokoro-int8-multi-lang-v1_0',
            'vits-piper-zh_CN-chaowen-medium-int8',
            'vits-zh-hf-fanchen-wnj',
          ]));
      final singleMale =
          withMale.where((pack) => !pack.isMultiSpeaker).toList();
      expect(singleMale.length, greaterThanOrEqualTo(2));
      for (final pack in singleMale) {
        expect(pack.femaleVoices, 0, reason: pack.id);
        expect(pack.tags, contains('男声'), reason: pack.id);
        expect(pack.speakers.narrator, [0], reason: pack.id);
      }
      expect(singleMale.map((pack) => pack.totalBytes).reduce(math.min),
          lessThan(20 * 1024 * 1024),
          reason: '至少有一个 20 MB 以内的男声包');
      for (final pack in builtinVoicePacks.where((p) => !p.isMultiSpeaker)) {
        expect(pack.maleVoices + pack.femaleVoices, 1,
            reason: '${pack.id} 必须标明是男声还是女声');
      }
      // 多角色包排在最前，其后单一男声，最后单一女声。
      final order = [
        for (final pack in builtinVoicePacks)
          pack.isMultiSpeaker
              ? 0
              : pack.maleVoices > 0
                  ? 1
                  : 2
      ];
      expect(order, [...order]..sort());
    });

    test('手动导入时按压缩包文件名匹配内置目录', () {
      expect(
          builtinVoicePackForArchive(
                  '/sdcard/Download/kokoro-int8-multi-lang-v1_1.tar.bz2')
              ?.id,
          'kokoro-int8-multi-lang-v1_1');
      expect(
          builtinVoicePackForArchive(r'C:\models\vits-melo-tts-zh_en.tar.bz2')
              ?.id,
          'vits-melo-tts-zh_en');
      expect(builtinVoicePackForArchive('kokoro-int8-multi-lang-v1_1.zip'),
          isNull);
      expect(builtinVoicePackForArchive('random.tar.bz2'), isNull);
      expect(
          builtinVoicePackForArchive(
                  'vits-piper-zh_CN-chaowen-medium-int8.tar.bz2')
              ?.id,
          'vits-piper-zh_CN-chaowen-medium-int8');
    });
  });

  group('VoicePackManager 校验失败处理', () {
    late Directory root;

    setUp(() async {
      SharedPreferences.setMockInitialValues({});
      root = await Directory.systemTemp.createTemp('voice_pack_test_');
    });

    tearDown(() async {
      if (await root.exists()) await root.delete(recursive: true);
    });

    test('下载文件 SHA256 不一致：删除文件、不安装、给出可重试的错误', () async {
      final spec = builtinVoicePack('matcha-icefall-zh-baker')!;
      final downloads = Directory('${root.path}/.downloads')
        ..createSync(recursive: true);
      // 预置与官方体积相同、内容错误的文件：跳过网络，直接进入校验。
      final files = <File>[];
      for (final item in spec.downloads) {
        final file =
            File('${downloads.path}/${item.fileName ?? item.archiveName}');
        final raf = file.openSync(mode: FileMode.write);
        raf.truncateSync(item.sizeBytes);
        raf.closeSync();
        files.add(file);
      }
      final manager = VoicePackManager(root: () async => root);
      await manager.download(spec.id);

      expect(manager.installed(spec.id), isNull);
      final entry =
          manager.entries.firstWhere((item) => item.spec.id == spec.id);
      expect(entry.phase, VoicePackPhase.failed);
      expect(entry.error, contains('SHA256'));
      expect(files.first.existsSync(), isFalse, reason: '校验失败的文件必须删除，不能被误用');
      expect(
          Directory(root.path)
              .listSync()
              .whereType<Directory>()
              .map(
                  (dir) => dir.uri.pathSegments.where((s) => s.isNotEmpty).last)
              .where((name) => !name.startsWith('.')),
          isEmpty,
          reason: '没有安装任何语音包目录');
    });

    test('导入无法识别的 .onnx 或不支持的格式时报错，不安装', () async {
      final manager = VoicePackManager(root: () async => root);
      final junk = File('${root.path}/hifigan_v2.onnx')
        ..writeAsStringSync('not a model');
      await expectLater(
        manager.importFile(junk.path),
        throwsA(isA<VoicePackException>()
            .having((error) => error.message, 'message', contains('SHA256'))),
      );
      final text = File('${root.path}/voices.txt')..writeAsStringSync('x');
      await expectLater(
        manager.importFile(text.path),
        throwsA(isA<VoicePackException>()),
      );
      await expectLater(
        manager.importFile('${root.path}/missing.tar.bz2'),
        throwsA(isA<VoicePackException>()),
      );
      expect(manager.activePack, isNull);
    });
  });
}
