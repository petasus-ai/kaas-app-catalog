# Makes the user of apiReader, who may read what NetBox records and change nothing, with the token of its Secret.
# It runs at each start, in NetBox's own Python (manage.py shell), and changes nothing when all is there.
import os

from django.contrib.contenttypes.models import ContentType
from users.models import ObjectPermission, Token, User

name = os.environ['READER_NAME']
key, plain = os.environ['READER_TOKEN'].removeprefix('nbt_').split('.')

user, made = User.objects.get_or_create(username=name)
if made:
    user.set_unusable_password()
    user.save()

permission, _ = ObjectPermission.objects.get_or_create(
    name=f'{name}: read', defaults={'actions': ['view'], 'description': "Made by the app's value apiReader"})
apps = 'circuits', 'dcim', 'ipam', 'tenancy', 'virtualization', 'vpn', 'wireless'
permission.object_types.set(
    [t for t in ContentType.objects.filter(app_label__in=apps) if t.model_class()]
    + list(ContentType.objects.filter(app_label='extras', model='tag')))
permission.users.set([user])

token = Token.objects.filter(key=key).first()
if token is None or not token.validate(plain):
    Token.objects.filter(user=user).delete()
    Token(user=user, version=2, key=key, token=plain, write_enabled=False, description="The app's value apiReader").save()
    print(f'Made the token of the user {name}.')
