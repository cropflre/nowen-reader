import 'dart:convert';

import 'audiobook_models.dart';

/// 跨端约定的角色哈希：FNV-1a 32 位，作用于去空白、转小写后的名字的 UTF-8 字节。
/// 必须与 Go 端 service.SpeakerHash、Web 端 speakerHash 完全一致，
/// 同一角色才能在服务端、离线包、端侧模型之间保持同一音色。
int audioBookSpeakerHash(String speaker) {
  var hash = 0x811c9dc5;
  for (final byte in utf8.encode(speaker.trim().toLowerCase())) {
    hash ^= byte;
    hash = (hash * 0x01000193) & 0xffffffff;
  }
  return hash;
}

/// 与 Go 端 NormalizeAudiobookGender 一致。
String normalizeAudioBookGender(String gender) {
  switch (gender.trim().toLowerCase()) {
    case 'male':
    case 'm':
    case 'man':
    case 'boy':
    case '男':
    case '男性':
    case '男声':
    case '男生':
      return 'male';
    case 'female':
    case 'f':
    case 'woman':
    case 'girl':
    case '女':
    case '女性':
    case '女声':
    case '女生':
      return 'female';
  }
  return '';
}

/// 与 Go 端 AudiobookVoiceRole 一致：对白按性别映射，未知性别归旁白。
String audioBookVoiceRoleFor(String type, String gender) {
  switch (type.trim().toLowerCase()) {
    case 'dialogue':
      switch (normalizeAudioBookGender(gender)) {
        case 'male':
          return AudioBookVoiceRole.male;
        case 'female':
          return AudioBookVoiceRole.female;
      }
      return AudioBookVoiceRole.narrator;
    case 'thought':
      return AudioBookVoiceRole.thought;
    case 'system':
      return AudioBookVoiceRole.system;
  }
  return AudioBookVoiceRole.narrator;
}

/// 在音色池中为说话人选位，与 Go 端 ResolveTTSVoice 一致：
/// 有角色表序号 [castIndex]（≥0）时按序号轮转，前 poolSize 个同性别角色互不撞声；
/// 否则池中多于一个音色且说话人非空时按哈希取模，再否则取第一个。
int audioBookVoiceSlot(String speaker, int poolSize, {int castIndex = -1}) {
  if (poolSize <= 1) return 0;
  if (castIndex >= 0) return castIndex % poolSize;
  final name = speaker.trim();
  if (name.isEmpty) return 0;
  return audioBookSpeakerHash(name) % poolSize;
}

/// 端侧模型的说话人编号表：角色 → 说话人编号池。
class OnDeviceSpeakerMap {
  const OnDeviceSpeakerMap({
    this.narrator = const [0],
    this.male = const [],
    this.female = const [],
    this.thought = const [],
    this.system = const [],
  });

  final List<int> narrator;
  final List<int> male;
  final List<int> female;
  final List<int> thought;
  final List<int> system;

  factory OnDeviceSpeakerMap.fromJson(Map<String, dynamic> json) {
    List<int> ids(Object? value) => value is List
        ? [
            for (final item in value)
              if (item is num) item.toInt()
          ]
        : const [];
    final narrator = ids(json['narrator']);
    return OnDeviceSpeakerMap(
      narrator: narrator.isEmpty ? const [0] : narrator,
      male: ids(json['male']),
      female: ids(json['female']),
      thought: ids(json['thought']),
      system: ids(json['system']),
    );
  }

  Map<String, dynamic> toJson() => {
        'narrator': narrator,
        'male': male,
        'female': female,
        'thought': thought,
        'system': system,
      };

  /// 返回该分段应使用的说话人编号；[narratorOverride] 为用户在设置里试听后选定的旁白。
  int speakerFor(AudioBookSegment segment, {int? narratorOverride}) {
    final narratorId = narratorOverride ?? narrator.first;
    final role = segment.voiceRole == AudioBookVoiceRole.narrator &&
            segment.type == 'dialogue'
        ? audioBookVoiceRoleFor(segment.type, segment.gender)
        : segment.voiceRole;
    switch (role) {
      case AudioBookVoiceRole.male:
      case AudioBookVoiceRole.female:
        final pool = role == AudioBookVoiceRole.male ? male : female;
        if (pool.isEmpty) return narratorId;
        return pool[audioBookVoiceSlot(segment.speaker, pool.length,
            castIndex: segment.castIndex)];
      case AudioBookVoiceRole.thought:
        return thought.isEmpty ? narratorId : thought.first;
      case AudioBookVoiceRole.system:
        return system.isEmpty ? narratorId : system.first;
    }
    return narratorId;
  }
}
