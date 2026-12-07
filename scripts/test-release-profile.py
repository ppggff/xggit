#!/usr/bin/env python3
import base64
import importlib.util
import json
import os
from pathlib import Path
import tempfile
import unittest

spec=importlib.util.spec_from_file_location('release_profile',Path(__file__).with_name('build-macos-config.py'))
build=importlib.util.module_from_spec(spec);spec.loader.exec_module(build)
class ProfileTests(unittest.TestCase):
    def setUp(self):
        self.old=os.environ.pop('XGGIT_RELEASE_CONFIG',None)
        self.temp=tempfile.TemporaryDirectory()
    def tearDown(self):
        os.environ.pop('XGGIT_RELEASE_CONFIG',None)
        if self.old is not None:os.environ['XGGIT_RELEASE_CONFIG']=self.old
        self.temp.cleanup()
    def read(self,**data):
        path=Path(self.temp.name)/'profile.json';path.write_text(json.dumps(data));os.environ['XGGIT_RELEASE_CONFIG']=str(path);return build.profile()
    def test_default_has_no_feed(self):
        self.assertEqual(build.profile()['feed'],'')
    def test_loopback_only_for_test(self):
        key=base64.b64encode(bytes(range(32))).decode()
        with self.assertRaises(ValueError):self.read(channel='stable',feed='http://127.0.0.1/update.json',publicKey=key)
        self.assertEqual(self.read(channel='test',feed='http://127.0.0.1/update.json',publicKey=key)['channel'],'test')
    def test_distribution_channels_require_feed_and_key(self):
        feed='https://example.test/update.json'
        key=base64.b64encode(bytes(range(32))).decode()
        for channel in ('stable', 'beta'):
            for config in ({}, {'feed': feed}, {'publicKey': key}):
                with self.subTest(channel=channel, config=config):
                    with self.assertRaises(ValueError):
                        self.read(channel=channel, **config)
            with self.subTest(channel=channel):
                profile=self.read(channel=channel, feed=feed, publicKey=key)
                self.assertEqual((profile['channel'], profile['feed'], profile['publicKey']), (channel, feed, key))
    def test_profile_rejects_partial_keys_and_unsafe_identity(self):
        for data in [{'feed':'https://example.test/update.json'},{'identifier':'bad identifier'},{'version':'1.2.3;anything'},{'privateKey':'must not be embedded'}]:
            with self.subTest(data=data):
                with self.assertRaises(ValueError):self.read(**data)
    def test_https_credentials_rejected(self):
        with self.assertRaises(ValueError):self.read(feed='https://name:password@example.test/update.json',publicKey=base64.b64encode(bytes(32)).decode())
if __name__=='__main__':unittest.main()
